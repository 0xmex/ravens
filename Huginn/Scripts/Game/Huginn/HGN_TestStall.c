#ifdef HGN_TEST
//! Test only: holds single frames on purpose so that the hitch detection can be checked on the test server.
//! Compiled only with -scrDefine HGN_TEST; without it this file is empty. Never use HGN_TEST on a live server.
//!
//! Schedule (ms since the first measured frame): an AI rifle squad spawns at the first spawn point at 20 s (so the
//! AI counts of the hitch lines can be checked against -logStats), one 250 ms stall at 45 s, three within 2 s at
//! 135 s (one event), one at 225 s together with a second squad spawned in the same frame (to check the event
//! counts and the involved mods of a hitch line). After each stall a NULL pointer exception on purpose, so Muninn's
//! mapping of script exceptions to mods can be checked (it must name Huginn). From 270 s to 330 s every frame takes
//! at least HGN_OVERLOAD_MS (overload, no exception): the game time then runs slower than the wall clock, so the
//! minute line's world= and t100= can be checked (expected about 0.77 for 130 ms frames).
//!
//! APIs: SCR_SpawnPoint.GetSpawnPoints(): scripts/Game/GameMode/Respawn/SCR_SpawnPoint.c:527;
//! GetGame().SpawnEntityPrefab(Resource.Load(...), world, params) with params.Transform[3]:
//! scripts/Game/Editor/Components/EditableEntity/SCR_EditableCharacterComponent.c:152-154.
class HGN_TestStall
{
	protected static const int HGN_STALL_MS = 250;

	//! Resolved with rdb_guid_of (Prefabs/Groups/OPFOR/Group_USSR_RifleSquad.et).
	protected static const ResourceName HGN_TEST_GROUP = "{E552DABF3636C2AD}Prefabs/Groups/OPFOR/Group_USSR_RifleSquad.et";
	protected static const int HGN_SPAWN_AT_MS = 20000;
	protected static const int HGN_OVERLOAD_MS = 130;
	protected static const int HGN_OVERLOAD_FROM_MS = 270000;
	protected static const int HGN_OVERLOAD_UNTIL_MS = 330000;

	protected int m_iStep;
	protected bool m_bSpawned;

	//------------------------------------------------------------------------------------------------
	//! Called once per frame with the time since the first frame; stalls when the next step is due.
	void Tick(int sinceStartMs)
	{
		if (!m_bSpawned && sinceStartMs >= HGN_SPAWN_AT_MS)
		{
			m_bSpawned = true;
			SpawnSquad();
		}

		if (sinceStartMs >= HGN_OVERLOAD_FROM_MS && sinceStartMs < HGN_OVERLOAD_UNTIL_MS)
		{
			int until = System.GetTickCount() + HGN_OVERLOAD_MS;
			while (System.GetTickCount() < until)
			{
			}
		}

		int due;
		switch (m_iStep)
		{
			case 0: due = 45000; break;
			case 1: due = 135000; break;
			case 2: due = 135800; break;
			case 3: due = 136600; break;
			case 4: due = 225000; break;
			default: return;
		}

		if (sinceStartMs < due)
			return;

		m_iStep++;
		if (m_iStep == 5)
			SpawnSquad();
		int end = System.GetTickCount() + HGN_STALL_MS;
		while (System.GetTickCount() < end)
		{
		}
		ThrowTestException(); // last: the exception ends this call
	}

	//------------------------------------------------------------------------------------------------
	protected void ThrowTestException()
	{
		IEntity none;
		none.GetOrigin();
	}

	//------------------------------------------------------------------------------------------------
	protected void SpawnSquad()
	{
		array<SCR_SpawnPoint> points = SCR_SpawnPoint.GetSpawnPoints();
		if (!points || points.IsEmpty())
		{
			Print("HGN test: no spawn point, no AI squad", LogLevel.WARNING);
			return;
		}

		EntitySpawnParams params = new EntitySpawnParams();
		params.Transform[3] = points[0].GetOrigin();
		IEntity group = GetGame().SpawnEntityPrefab(Resource.Load(HGN_TEST_GROUP), GetGame().GetWorld(), params);
		PrintFormat("HGN test: AI squad spawned=%1 at %2", group != null, params.Transform[3], level: LogLevel.NORMAL);
	}
}
#endif
