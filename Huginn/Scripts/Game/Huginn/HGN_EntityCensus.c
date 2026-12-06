//! Huginn (Ravens): counts the dynamic entities in the world per addon, spread over many frames, and prints one line
//! per pass:
//!   HGN 1 ents why=timer total=38211 vanilla=30102 noprefab=12 unknown=0 mods=RHS-StatusQuo:5120,ACECoreDev:900
//!     more=3 moresum=77 s=17 maxms=2
//!
//! A hint, not proof: an entity counts for the addon that defines its prefab. A vanilla prefab that a mod only
//! modifies counts as vanilla, otherwise a mod that touches the soldier prefab would get every soldier.
//!
//! Cost: the world is split into HGN_GRID x HGN_GRID tiles and one tile is queried per frame (a pass takes
//! HGN_GRID^2 frames). The addon of a prefab is looked up once and cached; at most HGN_RESOLVE_PER_FRAME new prefabs
//! per frame. If a tile takes HGN_SPLIT_MS or more, the remaining tiles of the pass are queried in quarters.
//! maxms is the census' most expensive frame (query plus lookups).
//!
//! total is not -logStats' Dynam: most of it are entities placed in the world without prefab (noprefab, mostly
//! GenericEntity: 3028 of 3894 on Arland, 20742 of 23537 on Kunar), which do not change during a session.
//! Entities a mod spawns from vanilla prefabs count as vanilla: the census tells whose prefabs fill the world,
//! not whose script spawned them.
//!
//! APIs (data007 unless noted):
//! - BaseWorld.GetBoundBox: scripts/Game/Editor/Components/Editor/SCR_CameraEditorComponent.c:128
//! - BaseWorld.QueryEntitiesByAABB(mins, maxs, callback, filter, flags): engine API (BaseWorld); method callback as in
//!   scripts/Game/Destruction/Building/SCR_DestructibleBuildingEntity.c:1116; flags as in
//!   scripts/WorkbenchGame/ResourceManager/BIKI/SCR_BIKIExportTerrainStatisticsPlugin.c:356
//! - EQueryEntitiesFlags.DYNAMIC: scripts/Game/GameMode/Respawn/SCR_SpawnPoint.c (QueryEntitiesBySphere)
//! - IEntity.GetPrefabData().GetPrefabName(): scripts/Game/Editor/Components/EditableEntity/SCR_EditableGroupComponent.c:473
//! - BaseContainerTools.LoadContainer(...).GetResource().ToBaseContainer().GetSourceAddons(out names):
//!   scripts/Game/Global/SCR_AddonTools.c:25-55
//! - GameProject.GetLoadedAddons, GetAddonID, IsVanillaAddon: scripts/Game/Global/SCR_AddonTools.c (LoadAddons)
//! - map Find(key, out value), GetKey(0), GetElement(0), Remove(key): scripts/Game/Inventory/
//!   SCR_InventoryStorageManagerComponent.c (SCR_ResupplyMagazinesCallback)
//! - SCR_StringHelper.Join: scripts/Game/Helpers/SCR_StringHelper.c:641
class HGN_EntityCensus
{
	protected static const int HGN_GRID = 32;
	protected static const int HGN_SPLIT_MS = 5;
	protected static const int HGN_RESOLVE_PER_FRAME = 20;
	protected static const int HGN_FIRST_PASS_MS = 60000;
	protected static const int HGN_TOP = 10;

	//! Owner codes in the prefab cache besides a mod index (0 and up).
	protected static const int HGN_OWNER_VANILLA = -1;
	protected static const int HGN_OWNER_UNKNOWN = -2;

	protected int m_iFormat;
	protected int m_iIntervalMs; // huginn.json "censusMinutes"; 0: passes only after hitches

	// Addons: ID -> vanilla, filled once at start
	protected ref map<string, bool> m_mAddonVanilla = new map<string, bool>();

	// Prefab -> owner (HGN_OWNER_* or index into m_aModIds); grows with the number of distinct prefabs only
	protected ref map<string, int> m_mPrefabOwner = new map<string, int>();
	protected ref array<string> m_aModIds = {};

	// Current pass
	protected bool m_bRunning;
	protected string m_sWhy;
	protected int m_iPassStartTick;
	protected int m_iNextPassTick;
	protected int m_iTile;
	protected int m_iQuarter;
	protected bool m_bSplit;
	protected int m_iMaxFrameMs;
	protected vector m_vMin;
	protected vector m_vMax;
	protected float m_fTileX;
	protected float m_fTileZ;
	protected float m_fQueryX0;
	protected float m_fQueryX1;
	protected float m_fQueryZ0;
	protected float m_fQueryZ1;

	protected int m_iTotal;
	protected int m_iVanilla;
	protected int m_iNoPrefab;
	protected int m_iUnknown;
	protected ref array<int> m_aModCounts = {};
	//! Entities of prefabs whose owner is not looked up yet, per prefab
	protected ref map<string, int> m_mPending = new map<string, int>();

#ifdef HGN_TEST
	protected int m_iTestListsPrinted;
	//! Class name -> count of the entities without prefab, printed after each pass
	protected ref map<string, int> m_mTestNoPrefab = new map<string, int>();
#endif

	//------------------------------------------------------------------------------------------------
	void HGN_EntityCensus(int format, int intervalMinutes)
	{
		m_iFormat = format;
		m_iIntervalMs = intervalMinutes * 60000;
		array<string> guids = {};
		GameProject.GetLoadedAddons(guids);
		foreach (string guid : guids)
		{
			m_mAddonVanilla.Set(GameProject.GetAddonID(guid), GameProject.IsVanillaAddon(guid));
		}
	}

	//------------------------------------------------------------------------------------------------
	//! Starts a pass now unless one is running (called at a hitch event).
	void Request(string why)
	{
		if (!m_bRunning)
			Start(why, System.GetTickCount());
	}

	//------------------------------------------------------------------------------------------------
	//! Called once per frame; returns the ms it spent (for Huginn's own cost).
	int Tick(int now)
	{
		if (m_iNextPassTick == 0)
			m_iNextPassTick = now + HGN_FIRST_PASS_MS;

		if (!m_bRunning)
		{
			if (m_iIntervalMs == 0 || now < m_iNextPassTick)
				return 0;
			Start("timer", now);
			if (!m_bRunning)
				return 0;
		}

		int start = System.GetTickCount();

		if (m_iTile < HGN_GRID * HGN_GRID)
			QueryNext();

		ResolvePending();

		int ms = System.GetTickCount() - start;
		if (ms > m_iMaxFrameMs)
			m_iMaxFrameMs = ms;

		if (m_iTile >= HGN_GRID * HGN_GRID && m_mPending.IsEmpty())
			Finish();

		return ms;
	}

	//------------------------------------------------------------------------------------------------
	protected void Start(string why, int now)
	{
		m_iNextPassTick = now + m_iIntervalMs;

		BaseWorld world = GetGame().GetWorld();
		if (!world)
			return;
		world.GetBoundBox(m_vMin, m_vMax);
		m_fTileX = (m_vMax[0] - m_vMin[0]) / HGN_GRID;
		m_fTileZ = (m_vMax[2] - m_vMin[2]) / HGN_GRID;
		if (m_fTileX <= 0 || m_fTileZ <= 0)
			return;

		m_bRunning = true;
		m_sWhy = why;
		m_iPassStartTick = now;
		m_iTile = 0;
		m_iQuarter = 0;
		m_bSplit = false;
		m_iMaxFrameMs = 0;
		m_iTotal = 0;
		m_iVanilla = 0;
		m_iNoPrefab = 0;
		m_iUnknown = 0;
		for (int i = 0; i < m_aModCounts.Count(); i++)
		{
			m_aModCounts[i] = 0;
		}
	}

	//------------------------------------------------------------------------------------------------
	//! Queries the next tile, or the next quarter of it once the pass is split.
	protected void QueryNext()
	{
		int col = m_iTile % HGN_GRID;
		int row = m_iTile / HGN_GRID;
		m_fQueryX0 = m_vMin[0] + col * m_fTileX;
		m_fQueryX1 = m_fQueryX0 + m_fTileX;
		m_fQueryZ0 = m_vMin[2] + row * m_fTileZ;
		m_fQueryZ1 = m_fQueryZ0 + m_fTileZ;

		if (m_bSplit)
		{
			float halfX = m_fTileX * 0.5;
			float halfZ = m_fTileZ * 0.5;
			if (m_iQuarter % 2 == 1)
				m_fQueryX0 += halfX;
			if (m_iQuarter >= 2)
				m_fQueryZ0 += halfZ;
			m_fQueryX1 = m_fQueryX0 + halfX;
			m_fQueryZ1 = m_fQueryZ0 + halfZ;
		}

		int start = System.GetTickCount();
		vector mins = Vector(m_fQueryX0, m_vMin[1], m_fQueryZ0);
		vector maxs = Vector(m_fQueryX1, m_vMax[1], m_fQueryZ1);
		GetGame().GetWorld().QueryEntitiesByAABB(mins, maxs, CountEntity, null, EQueryEntitiesFlags.DYNAMIC);
		int ms = System.GetTickCount() - start;

		if (m_bSplit)
		{
			m_iQuarter++;
			if (m_iQuarter < 4)
				return;
			m_iQuarter = 0;
		}
		else if (ms >= HGN_SPLIT_MS)
		{
			m_bSplit = true;
		}
		m_iTile++;
	}

	//------------------------------------------------------------------------------------------------
	//! Query callback: counts an entity once, in the query box that holds its origin.
	protected bool CountEntity(IEntity entity)
	{
		vector pos = entity.GetOrigin();
		if (pos[0] < m_fQueryX0 || pos[0] >= m_fQueryX1 || pos[2] < m_fQueryZ0 || pos[2] >= m_fQueryZ1)
			return true;

		m_iTotal++;
		EntityPrefabData data = entity.GetPrefabData();
		string prefab;
		if (data)
			prefab = data.GetPrefabName();
		if (prefab.IsEmpty())
		{
			m_iNoPrefab++;
#ifdef HGN_TEST
			// class name: scripts/Game/AI/SCR_AIAgentDebugPanel.c:670
			int n;
			m_mTestNoPrefab.Find(entity.ClassName(), n);
			m_mTestNoPrefab.Set(entity.ClassName(), n + 1);
#endif
			return true;
		}

		int owner;
		if (m_mPrefabOwner.Find(prefab, owner))
		{
			Add(owner, 1);
			return true;
		}
		int pending;
		m_mPending.Find(prefab, pending);
		m_mPending.Set(prefab, pending + 1);
		return true;
	}

	//------------------------------------------------------------------------------------------------
	protected void Add(int owner, int count)
	{
		if (owner == HGN_OWNER_VANILLA)
			m_iVanilla += count;
		else if (owner == HGN_OWNER_UNKNOWN)
			m_iUnknown += count;
		else
			m_aModCounts[owner] = m_aModCounts[owner] + count;
	}

	//------------------------------------------------------------------------------------------------
	//! Looks up the owners of up to HGN_RESOLVE_PER_FRAME new prefabs and adds their counted entities.
	protected void ResolvePending()
	{
		for (int i = 0; i < HGN_RESOLVE_PER_FRAME && !m_mPending.IsEmpty(); i++)
		{
			string prefab = m_mPending.GetKey(0);
			int count = m_mPending.GetElement(0);
			m_mPending.Remove(prefab);

			int owner = Resolve(prefab);
			m_mPrefabOwner.Set(prefab, owner);
			Add(owner, count);
		}
	}

	//------------------------------------------------------------------------------------------------
	//! The addon that defines the prefab, as in SCR_AddonTool.GetResourceAddons.
	//! GetSourceAddons lists the defining addon first, then the addons that modify the prefab (test server, Kunar
	//! modset, 6 December 2026: Character_USSR_MG.et gives ArmaReforger,SilencePVEMod,DCOAI).
	protected int Resolve(string prefab)
	{
		Resource resource = BaseContainerTools.LoadContainer(prefab);
		if (!resource)
			return HGN_OWNER_UNKNOWN;
		BaseResourceObject container = resource.GetResource();
		if (!container)
			return HGN_OWNER_UNKNOWN;
		BaseContainer base = container.ToBaseContainer();
		if (!base)
			return HGN_OWNER_UNKNOWN;

		array<string> addons = {};
		base.GetSourceAddons(addons);
		if (addons.IsEmpty())
			return HGN_OWNER_UNKNOWN;

#ifdef HGN_TEST
		if (m_iTestListsPrinted < 20 && addons.Count() > 1)
		{
			m_iTestListsPrinted++;
			PrintFormat("HGN test addons prefab=%1 list=%2", prefab, SCR_StringHelper.Join(",", addons),
				level: LogLevel.NORMAL);
		}
#endif

		string id = addons[0];
		bool isVanilla;
		if (m_mAddonVanilla.Find(id, isVanilla) && isVanilla)
			return HGN_OWNER_VANILLA;

		int index = m_aModIds.Find(id);
		if (index < 0)
		{
			index = m_aModIds.Insert(id);
			m_aModCounts.Insert(0);
		}
		return index;
	}

	//------------------------------------------------------------------------------------------------
	//! Prints the pass line with the HGN_TOP mods with the most entities.
	protected void Finish()
	{
		m_bRunning = false;

		string mods;
		int shown, moreSum;
		array<bool> used = {};
		used.Resize(m_aModCounts.Count());
		for (int n = 0; n < HGN_TOP; n++)
		{
			int best = -1;
			for (int i = 0; i < m_aModCounts.Count(); i++)
			{
				if (!used[i] && m_aModCounts[i] > 0 && (best < 0 || m_aModCounts[i] > m_aModCounts[best]))
					best = i;
			}
			if (best < 0)
				break;
			used[best] = true;
			if (shown > 0)
				mods += ",";
			mods += m_aModIds[best] + ":" + m_aModCounts[best];
			shown++;
		}
		int more;
		for (int i = 0; i < m_aModCounts.Count(); i++)
		{
			if (!used[i] && m_aModCounts[i] > 0)
			{
				more++;
				moreSum += m_aModCounts[i];
			}
		}

		string line = string.Format("HGN %1 ents why=%2 total=%3 vanilla=%4 noprefab=%5 unknown=%6", m_iFormat, m_sWhy,
			m_iTotal, m_iVanilla, m_iNoPrefab, m_iUnknown);
		line += string.Format(" mods=%1 more=%2 moresum=%3 s=%4 maxms=%5", mods, more, moreSum,
			Math.Round((System.GetTickCount() - m_iPassStartTick) / 1000), m_iMaxFrameMs);
		PrintFormat("%1", line, level: LogLevel.NORMAL);

#ifdef HGN_TEST
		string classes;
		foreach (string name, int count : m_mTestNoPrefab)
		{
			classes += string.Format(" %1:%2", name, count);
		}
		PrintFormat("HGN test noprefab%1", classes, level: LogLevel.NORMAL);
		m_mTestNoPrefab.Clear();
#endif
	}
}
