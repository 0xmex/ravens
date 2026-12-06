//! Huginn (Ravens): counts a few cheap vanilla events (joins, leaves, player spawns, spawns and deaths of
//! controllable entities, registered editable entities) per frame, per second and per minute, so hitch lines and
//! minute lines can say what happened around a hitch. For the frames of a hitch event it also names the mods
//! involved: the addons that define or modify the prefabs of the entities spawned, killed or registered in those
//! frames.
//!
//! Cost outside hitches: one increment per event, and for spawn, death and edit events one array assignment into a
//! fixed buffer. Prefab names are read only in hitch frames, addons are looked up only when the event closes (at
//! most HGN_EVENT_PREFABS per event, each prefab once per session).
//!
//! APIs (data007):
//! - SCR_BaseGameMode.GetOnPlayerConnected/GetOnPlayerDisconnected/GetOnPlayerSpawned/GetOnControllableSpawned/
//!   GetOnControllableDestroyed: scripts/Game/GameMode/SCR_BaseGameMode.c:615, 623, 635, 655, 659; callback types
//!   :110, :114, :118, :122; invoked at :911, :982, :1483, :1332, :1353
//! - Insert/Remove on the game mode as in scripts/Game/Systems/SCR_AmbientVehicleSystem.c:53-73 and
//!   scripts/Game/Systems/SCR_VoiceoverSystem.c:60-82 (OnControllableDestroyed signature :171)
//! - SCR_InstigatorContextData.GetVictimEntity: scripts/Game/Damage/SCR_InstigatorContextData.c:81
//! - SCR_EditableEntityCore.Event_OnEntityRegistered: scripts/Game/Editor/Core/SCR_EditableEntityCore.c:53, invoked
//!   with the SCR_EditableEntityComponent at :137; access as in
//!   scripts/Game/Editor/Components/Editor/SCR_PlayersManagerEditorComponent.c:454-455
//! - Addons of a prefab: see HGN_EntityCensus (GetSourceAddons, defining addon first)
//! - string.Split(",", out, true): scripts/Game/GameMode/Statistics/SCR_GameModeStatistics.c:156
//! - member array with initializer: scripts/Game/UI/Characters/SCR_CharacterComponent.c:24
class HGN_EventCounter
{
	static const int HGN_JOIN = 0;
	static const int HGN_LEFT = 1;
	static const int HGN_PSPAWN = 2;
	static const int HGN_SPAWN = 3;
	static const int HGN_DEATH = 4;
	static const int HGN_EDIT = 5;
	static const int HGN_KINDS = 6;

	protected static const int HGN_FRAME_ENTITIES = 32;
	protected static const int HGN_EVENT_PREFABS = 32;
	protected static const int HGN_BEFORE_SECONDS = 10;

	protected ref array<string> m_aNames = {"join", "left", "pspawn", "spawn", "death", "edit"};

	// counts since the last frame, in the current second, in the current minute, in the open hitch event and in the
	// seconds before it
	protected ref array<int> m_aFrame = {};
	protected ref array<int> m_aSecond = {};
	protected ref array<int> m_aMinute = {};
	protected ref array<int> m_aEvent = {};
	protected ref array<int> m_aBefore = {};

	// per-second ring, HGN_KINDS values per second, same length as the sampler's ring
	protected int m_iRingSeconds;
	protected bool m_bEnabled; // huginn.json "events"
	protected bool m_bMods;    // huginn.json "eventMods"
	protected ref array<int> m_aRing = {};
	protected int m_iRingHead;
	protected int m_iRingCount;

	// entities of spawn, death and edit events since the last frame (only read when the frame is a hitch)
	protected ref array<IEntity> m_aFrameEntities = {};
	protected int m_iFrameEntities;
	protected int m_iFrameEntitiesLost;

	// prefabs of the open hitch event
	protected ref array<string> m_aEventPrefabs = {};
	protected int m_iEventPrefabs;
	protected int m_iEventPrefabsLost;

	//! prefab -> involved mods, comma-separated addon IDs without the vanilla ones ("" for vanilla only)
	protected ref map<string, string> m_mPrefabMods = new map<string, string>();
	protected ref map<string, bool> m_mAddonVanilla = new map<string, bool>();

	protected SCR_BaseGameMode m_GameMode;
	protected SCR_EditableEntityCore m_EditableCore;

	//------------------------------------------------------------------------------------------------
	void HGN_EventCounter(int ringSeconds, bool enabled, bool mods)
	{
		m_iRingSeconds = ringSeconds;
		m_bEnabled = enabled;
		m_bMods = enabled && mods;
		m_aFrame.Resize(HGN_KINDS);
		m_aSecond.Resize(HGN_KINDS);
		m_aMinute.Resize(HGN_KINDS);
		m_aEvent.Resize(HGN_KINDS);
		m_aBefore.Resize(HGN_KINDS);
		m_aRing.Resize(ringSeconds * HGN_KINDS);
		m_aFrameEntities.Resize(HGN_FRAME_ENTITIES);
		m_aEventPrefabs.Resize(HGN_EVENT_PREFABS);

		array<string> guids = {};
		GameProject.GetLoadedAddons(guids);
		foreach (string guid : guids)
		{
			m_mAddonVanilla.Set(GameProject.GetAddonID(guid), GameProject.IsVanillaAddon(guid));
		}
	}

	//------------------------------------------------------------------------------------------------
	//! Subscribes to the game mode and the editable entity core once they exist; called once per second.
	void TrySubscribe()
	{
		if (!m_bEnabled)
			return;
		if (!m_GameMode)
		{
			m_GameMode = SCR_BaseGameMode.Cast(GetGame().GetGameMode());
			if (m_GameMode)
			{
				m_GameMode.GetOnPlayerConnected().Insert(OnPlayerConnected);
				m_GameMode.GetOnPlayerDisconnected().Insert(OnPlayerDisconnected);
				m_GameMode.GetOnPlayerSpawned().Insert(OnPlayerSpawned);
				m_GameMode.GetOnControllableSpawned().Insert(OnControllableSpawned);
				m_GameMode.GetOnControllableDestroyed().Insert(OnControllableDestroyed);
			}
		}
		if (!m_EditableCore)
		{
			m_EditableCore = SCR_EditableEntityCore.Cast(SCR_EditableEntityCore.GetInstance(SCR_EditableEntityCore));
			if (m_EditableCore)
				m_EditableCore.Event_OnEntityRegistered.Insert(OnEditableRegistered);
		}
	}

	//------------------------------------------------------------------------------------------------
	void Unsubscribe()
	{
		if (m_GameMode)
		{
			m_GameMode.GetOnPlayerConnected().Remove(OnPlayerConnected);
			m_GameMode.GetOnPlayerDisconnected().Remove(OnPlayerDisconnected);
			m_GameMode.GetOnPlayerSpawned().Remove(OnPlayerSpawned);
			m_GameMode.GetOnControllableSpawned().Remove(OnControllableSpawned);
			m_GameMode.GetOnControllableDestroyed().Remove(OnControllableDestroyed);
		}
		if (m_EditableCore)
			m_EditableCore.Event_OnEntityRegistered.Remove(OnEditableRegistered);
	}

	//------------------------------------------------------------------------------------------------
	protected void OnPlayerConnected(int playerId)
	{
		m_aFrame[HGN_JOIN] = m_aFrame[HGN_JOIN] + 1;
	}

	//------------------------------------------------------------------------------------------------
	protected void OnPlayerDisconnected(int playerId, KickCauseCode cause = KickCauseCode.NONE, int timeout = -1)
	{
		m_aFrame[HGN_LEFT] = m_aFrame[HGN_LEFT] + 1;
	}

	//------------------------------------------------------------------------------------------------
	protected void OnPlayerSpawned(int playerId, IEntity player)
	{
		m_aFrame[HGN_PSPAWN] = m_aFrame[HGN_PSPAWN] + 1;
	}

	//------------------------------------------------------------------------------------------------
	//! Raised per character, AI included (test squad of 6: spawn:6, its group only as edit; 6 December 2026). Whether
	//! vehicles raise it is not verified.
	protected void OnControllableSpawned(IEntity entity)
	{
		m_aFrame[HGN_SPAWN] = m_aFrame[HGN_SPAWN] + 1;
		Remember(entity);
	}

	//------------------------------------------------------------------------------------------------
	protected void OnControllableDestroyed(notnull SCR_InstigatorContextData instigatorContextData)
	{
		m_aFrame[HGN_DEATH] = m_aFrame[HGN_DEATH] + 1;
		Remember(instigatorContextData.GetVictimEntity());
	}

	//------------------------------------------------------------------------------------------------
	protected void OnEditableRegistered(SCR_EditableEntityComponent editable)
	{
		m_aFrame[HGN_EDIT] = m_aFrame[HGN_EDIT] + 1;
		if (editable)
			Remember(editable.GetOwner());
	}

	//------------------------------------------------------------------------------------------------
	protected void Remember(IEntity entity)
	{
		if (!entity || !m_bMods)
			return;
		if (m_iFrameEntities >= HGN_FRAME_ENTITIES)
		{
			m_iFrameEntitiesLost++;
			return;
		}
		m_aFrameEntities[m_iFrameEntities] = entity;
		m_iFrameEntities++;
	}

	//------------------------------------------------------------------------------------------------
	//! Ends a frame. hitch: 0 no hitch frame, 1 first frame of a new hitch event, 2 further frame of the open event.
	//! Before the end of the warm-up (counted false) the events are dropped: loading the world registers hundreds
	//! of editable entities (Arland: 667 in the first minute), which would drown the session's numbers.
	void EndFrame(int hitch, bool counted)
	{
		if (!m_bEnabled)
			return;
		if (!counted)
		{
			for (int k = 0; k < HGN_KINDS; k++)
			{
				m_aFrame[k] = 0;
			}
			for (int i = 0; i < m_iFrameEntities; i++)
			{
				m_aFrameEntities[i] = null;
			}
			m_iFrameEntities = 0;
			m_iFrameEntitiesLost = 0;
			return;
		}

		if (hitch == 1)
		{
			for (int k = 0; k < HGN_KINDS; k++)
			{
				m_aEvent[k] = 0;
				m_aBefore[k] = m_aSecond[k] + SumRing(k, HGN_BEFORE_SECONDS);
			}
			m_iEventPrefabs = 0;
			m_iEventPrefabsLost = 0;
		}
		if (hitch > 0)
		{
			for (int k = 0; k < HGN_KINDS; k++)
			{
				m_aEvent[k] = m_aEvent[k] + m_aFrame[k];
			}
			KeepPrefabs();
		}

		for (int k = 0; k < HGN_KINDS; k++)
		{
			m_aSecond[k] = m_aSecond[k] + m_aFrame[k];
			m_aMinute[k] = m_aMinute[k] + m_aFrame[k];
			m_aFrame[k] = 0;
		}
		for (int i = 0; i < m_iFrameEntities; i++)
		{
			m_aFrameEntities[i] = null;
		}
		m_iFrameEntities = 0;
		m_iFrameEntitiesLost = 0;
	}

	//------------------------------------------------------------------------------------------------
	//! Copies the prefab names of the hitch frame's entities into the event (strings only in hitch frames).
	protected void KeepPrefabs()
	{
		m_iEventPrefabsLost += m_iFrameEntitiesLost;
		for (int i = 0; i < m_iFrameEntities; i++)
		{
			IEntity entity = m_aFrameEntities[i];
			if (!entity)
				continue;
			if (m_iEventPrefabs >= HGN_EVENT_PREFABS)
			{
				m_iEventPrefabsLost++;
				continue;
			}
			string prefab;
			EntityPrefabData data = entity.GetPrefabData();
			if (data)
				prefab = data.GetPrefabName();
			m_aEventPrefabs[m_iEventPrefabs] = prefab;
			m_iEventPrefabs++;
		}
	}

	//------------------------------------------------------------------------------------------------
	protected int SumRing(int kind, int seconds)
	{
		if (seconds > m_iRingCount)
			seconds = m_iRingCount;
		int sum;
		for (int i = 1; i <= seconds; i++)
		{
			int slot = (m_iRingHead - i + m_iRingSeconds) % m_iRingSeconds;
			sum += m_aRing[slot * HGN_KINDS + kind];
		}
		return sum;
	}

	//------------------------------------------------------------------------------------------------
	//! Stores the finished second; called with the sampler's CloseSecond.
	void CloseSecond()
	{
		for (int k = 0; k < HGN_KINDS; k++)
		{
			m_aRing[m_iRingHead * HGN_KINDS + k] = m_aSecond[k];
			m_aSecond[k] = 0;
		}
		m_iRingHead = (m_iRingHead + 1) % m_iRingSeconds;
		if (m_iRingCount < m_iRingSeconds)
			m_iRingCount++;
		TrySubscribe();
	}

	//------------------------------------------------------------------------------------------------
	//! " evh=... ev10=... evmods=..." for the hitch line of the event that just closed.
	string EventFields()
	{
		if (!m_bEnabled)
			return "";
		string fields = " evh=" + Counts(m_aEvent) + " ev10=" + Counts(m_aBefore);
		if (m_bMods)
			fields += " evmods=" + EventMods();
		m_iEventPrefabs = 0;
		return fields;
	}

	//------------------------------------------------------------------------------------------------
	//! " ev=..." for the minute line; starts the next minute.
	string MinuteField()
	{
		if (!m_bEnabled)
			return "";
		string field = " ev=" + Counts(m_aMinute);
		for (int k = 0; k < HGN_KINDS; k++)
		{
			m_aMinute[k] = 0;
		}
		return field;
	}

	//------------------------------------------------------------------------------------------------
	//! "kind:n,..." for the kinds above zero, "-" if none.
	protected string Counts(array<int> counts)
	{
		string text;
		for (int k = 0; k < HGN_KINDS; k++)
		{
			if (counts[k] <= 0)
				continue;
			if (!text.IsEmpty())
				text += ",";
			text += m_aNames[k] + ":" + counts[k];
		}
		if (text.IsEmpty())
			return "-";
		return text;
	}

	//------------------------------------------------------------------------------------------------
	//! "ModA:6,ModB:6,vanilla:2[,more:5]" over the prefabs of the event, "-" if none.
	protected string EventMods()
	{
		if (m_iEventPrefabs == 0 && m_iEventPrefabsLost == 0)
			return "-";

		map<string, int> tally = new map<string, int>();
		array<string> order = {};
		for (int i = 0; i < m_iEventPrefabs; i++)
		{
			string mods = ModsOf(m_aEventPrefabs[i]);
			array<string> ids = {};
			if (mods.IsEmpty())
				ids.Insert("vanilla");
			else
				mods.Split(",", ids, true);
			foreach (string id : ids)
			{
				int n;
				if (!tally.Find(id, n))
					order.Insert(id);
				tally.Set(id, n + 1);
			}
		}

		string text;
		foreach (string id : order)
		{
			if (!text.IsEmpty())
				text += ",";
			text += id + ":" + tally.Get(id);
		}
		if (m_iEventPrefabsLost > 0)
		{
			if (!text.IsEmpty())
				text += ",";
			text += "more:" + m_iEventPrefabsLost;
		}
		return text;
	}

	//------------------------------------------------------------------------------------------------
	//! Non-vanilla addons that define or modify the prefab, comma-separated; cached per prefab.
	protected string ModsOf(string prefab)
	{
		if (prefab.IsEmpty())
			return "";
		string mods;
		if (m_mPrefabMods.Find(prefab, mods))
			return mods;

		Resource resource = BaseContainerTools.LoadContainer(prefab);
		if (resource)
		{
			BaseResourceObject container = resource.GetResource();
			if (container)
			{
				BaseContainer base = container.ToBaseContainer();
				if (base)
				{
					array<string> addons = {};
					base.GetSourceAddons(addons);
					foreach (string id : addons)
					{
						bool isVanilla;
						if (m_mAddonVanilla.Find(id, isVanilla) && isVanilla)
							continue;
						if (!mods.IsEmpty())
							mods += ",";
						mods += id;
					}
				}
			}
		}
		m_mPrefabMods.Set(prefab, mods);
		return mods;
	}
}
