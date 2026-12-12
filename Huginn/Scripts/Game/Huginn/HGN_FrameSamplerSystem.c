//! Huginn (Ravens): measures every server frame, prints one summary line per minute and one line per hitch into
//! console.log.
//!
//! Lines (read by Muninn, format version HGN_FORMAT):
//!   HGN 1 start version=1.9.0
//!   HGN 1 addon guid=6B0B5C75E278A8F2 id=Huginn vanilla=0     (once per loaded addon, after the start line)
//!   HGN 1 server name="My Server"     (once: at the start from huginn.json, else with the first minute line that finds it)
//!   HGN 1 min s=60 frames=3598 worst=124 n50=2 n100=1 hitches=1 self=0 t33=120 t50=74 t100=124 world=1.000 ai=42
//!     [hsup=2] [mem=185432] ev=spawn:12,death:3
//!     t33/t50/t100: ms of the minute spent in frames of 33, 50, 100 ms or more (time, not count; Muninn weighs them
//!     into the impact on players). world: game time over wall time of the minute (below 1 when frames over 100 ms
//!     slow the game down). ai: active AI at the minute's end. Since Huginn 1.9.1; Muninn reads older lines without.
//!   HGN 1 hitch delay=5003 ms=312 n=2 base=16.8 players=4 ai=120 worst=17,18,...,312,... frames=60,60,...,41,...
//!     evh=spawn:6 ev10=join:1 evmods=SilencePVEMod:6,DCOAI:6     (HGN_EventCounter)
//!   HGN 1 ents why=timer total=38211 vanilla=30102 ... (HGN_EntityCensus, every 5 minutes and after a hitch)
//!   HGN 1 net id=3 s=60 rtt=21 ... / HGN 1 netwide players=8 ... (HGN_NetMonitor: each player's connection)
//!   HGN 1 stop s=180 frames=10790 worst=124
//!
//! The mod only observes. Per frame it does a few additions and comparisons, no allocation, no logging.
//!
//! Frame time comes from the wall clock (System.GetTickCount between two frames, whole milliseconds), not from
//! args.GetTimeSliceSeconds(). Test server, 5 December 2026: the wall clock gave 85 ms where -logStats gave 87.3 ms
//! in the same second, while the time slice reported exactly 100.0 ms (likely the first frame after loading, which
//! -logStats does not cover; whether the engine caps the time slice at 0.1 s stays open). The wall clock follows
//! -logStats, so it is the measure.
//!
//! Hitch: a frame of at least max(HGN_HITCH_FRAME_MS, HGN_HITCH_FACTOR x baseline) after the warm-up. The baseline is
//! an exponential moving average of the frame time that only learns from frames that are not hitches. The first
//! hitch frame opens an event; hitch frames in the next HGN_EVENT_MS belong to it. Then one line is printed with the
//! per-second values around it, and no new event starts before HGN_EVENT_COOLDOWN_MS after the first one. At most
//! HGN_HITCH_LINES_PER_HOUR lines per hour; events beyond that are only counted (hsup= in the minute line).
//!
//! APIs, all used the same way in vanilla (data007):
//! - GameSystem, InitInfo, OnInit, OnCleanup, OnUpdatePoint, ShouldBePaused:
//!   scripts/Game/Systems/SCR_AmbientPatrolSystem.c
//! - ESystemPoint.Frame: scripts/Game/Systems/EffectManagerSystem.c:7
//! - System.MemoryAllocationKB(): scripts/Game/Network/NetworkedStats/Stats/SCR_MemoryNetworkedStat.c:31
//! - System.GetTickCount(): scripts/Game/Editor/Components/Editor/SCR_ServerInfoEditorComponent.c:21
//! - PrintFormat(..., level: LogLevel.NORMAL): scripts/Game/Global/SCR_SortedArray.c:167
//! - GetGame().GetPlayerManager().GetPlayerCount(): scripts/Game/Components/Voting/SCR_VotingBase.c:402
//! - AIWorld.GetCurrentNumOfActiveAIs(): scripts/Game/generated/AI/AIWorld.c:19
//! - BaseWorld.GetWorldTime() (float, ms): scripts/Game/AI/Behavior/SCR_AIObserveUnknownFireBehavior.c:110
//! - float.ToString(lenDec: 1): scripts/Game/UserActions/SCR_CampaignBuildingBuildUserAction.c:230
//! - GameProject.GetLoadedAddons, GetAddonID, IsVanillaAddon: scripts/Game/Global/SCR_AddonTools.c (LoadAddons,
//!   IsVanillaAddon); signatures from the engine API (class GameProject)
//! The system must be listed in Configs/Systems/ChimeraSystemsConfig.conf (override in this addon).
class HGN_FrameSamplerSystem : GameSystem
{
	protected static const string HGN_VERSION = "1.9.0";
	protected static const int HGN_FORMAT = 1;

	//! Frames of this length or more count as long frames and as hitch-length frames, in ms.
	protected static const float HGN_LONG_FRAME_MS = 50;
	//! Frames of this length or more (below 30 FPS) count into t33 of the minute line, in ms.
	protected static const float HGN_SLOW_FRAME_MS = 33;
	protected static const float HGN_HITCH_FRAME_MS = 100;

	//! Hitch threshold relative to the baseline, and the weight of a new frame in the baseline.
	protected static const float HGN_HITCH_FACTOR = 3;
	protected static const float HGN_BASE_WEIGHT = 0.01;

	//! No hitch detection in the first HGN_WARMUP_MS after the first frame (loading the world).
	protected static const int HGN_WARMUP_MS = 30000;

	//! An event collects hitch frames for HGN_EVENT_MS, the next event starts at the earliest HGN_EVENT_COOLDOWN_MS
	//! after the start of the previous one.
	protected static const int HGN_EVENT_MS = 5000;
	protected static const int HGN_EVENT_COOLDOWN_MS = 10000;
	protected static const int HGN_HITCH_LINES_PER_HOUR = 60;

	//! Seconds before the hitch that the line shows; the seconds of the event window come on top.
	protected static const int HGN_HITCH_SECONDS_BEFORE = 30;

	//! Length of one summary, in ms of measured frame time.
	protected static const float HGN_MINUTE_MS = 60000;

	//! Per-second values of the last HGN_RING_SECONDS seconds.
	protected static const int HGN_RING_SECONDS = 64;

	//! Tick counts of the first and the previous frame; 0 before the first frame.
	protected int m_iFirstTick;
	protected int m_iLastTick;

	//! Moving average of the frame time, ms.
	protected float m_fBaseMs;

	// Current second
	protected float m_fSecondMs;
	protected int m_iSecondFrames;
	protected float m_fSecondWorstMs;

	// Ring buffer of finished seconds (allocated once in OnInit, fixed size)
	protected ref array<float> m_aRingWorstMs;
	protected ref array<int> m_aRingFrames;
	protected int m_iRingHead;
	protected int m_iRingCount;

	// Current minute
	protected float m_fMinuteMs;
	protected int m_iMinuteFrames;
	protected float m_fMinuteWorstMs;
	protected int m_iMinuteLong;
	protected int m_iMinuteHitch;
	protected int m_iMinuteEvents;
	protected int m_iMinuteSuppressed;
	protected int m_iMinuteCount;

	//! ms of the minute in frames of at least 33, 50 and 100 ms, and the world time at the minute's start
	//! (-1: not read yet).
	protected float m_fMinuteT33;
	protected float m_fMinuteT50;
	protected float m_fMinuteT100;
	protected float m_fMinuteWorldStart = -1;

	//! Huginn's own time in this minute (hitch lines, and the previous minute line), in ms.
	protected int m_iSelfMs;

	//! The server line was printed (once, when the server info has a name).
	protected bool m_bServerPrinted;

	// Hitch event
	protected bool m_bEventOpen;
	protected int m_iEventStartTick;
	protected int m_iCooldownUntilTick;
	protected float m_fEventWorstMs;
	protected int m_iEventFrames;
	protected float m_fEventBaseMs;
	protected int m_iEventPlayers;
	protected int m_iEventAI;
	protected int m_iHourLines;

	// Whole session
	protected float m_fSessionMs;
	protected int m_iSessionFrames;
	protected float m_fSessionWorstMs;

	protected ref HGN_Config m_Config;
	protected ref HGN_EntityCensus m_Census; // null when switched off in huginn.json
	protected ref HGN_EventCounter m_Events;
	protected ref HGN_ClientHub m_Clients;
	protected ref HGN_NetMonitor m_Net;

#ifdef HGN_NETCAL
	protected ref HGN_NetCal m_NetCal = new HGN_NetCal();
#endif
#ifdef HGN_TEST
	protected ref HGN_TestStall m_TestStall;
	protected ref array<AIAgent> m_aTestAgents = {};
#endif

	//------------------------------------------------------------------------------------------------
	override static void InitInfo(WorldSystemInfo outInfo)
	{
		outInfo
			.SetAbstract(false)
			.SetLocation(ESystemLocation.Server)
			.AddPoint(ESystemPoint.Frame);
	}

	//------------------------------------------------------------------------------------------------
	override event protected void OnInit()
	{
		m_aRingWorstMs = {};
		m_aRingWorstMs.Resize(HGN_RING_SECONDS);
		m_aRingFrames = {};
		m_aRingFrames.Resize(HGN_RING_SECONDS);

#ifdef HGN_TEST
		m_TestStall = new HGN_TestStall();
		Print("HGN test stalls are on (-scrDefine HGN_TEST), never use this on a live server", LogLevel.WARNING);
#endif

		Print(string.Format("HGN %1 start version=%2", HGN_FORMAT, HGN_VERSION), LogLevel.NORMAL);
		m_Config = new HGN_Config();
		m_Config.Load();
		PrintFormat("HGN %1 config %2", HGN_FORMAT, m_Config.Fields(), level: LogLevel.NORMAL);
		PrintServer(m_Config.m_sServerName);
		PrintModset();
		if (m_Config.m_bCensus)
			m_Census = new HGN_EntityCensus(HGN_FORMAT, m_Config.m_iCensusMinutes);
		m_Events = new HGN_EventCounter(HGN_RING_SECONDS, m_Config.m_bEvents, m_Config.m_bEventMods);
		m_Events.TrySubscribe();
		m_Clients = new HGN_ClientHub(HGN_FORMAT, m_Config.m_bClients);
		m_Clients.TrySubscribe();
		m_Net = new HGN_NetMonitor(HGN_FORMAT, m_Config.m_bNet);
	}

	//------------------------------------------------------------------------------------------------
	//! The running sampler, on the server only (as in scripts/Game/Systems/SCR_AmbientPatrolSystem.c:111-118).
	static HGN_FrameSamplerSystem GetInstance()
	{
		World world = GetGame().GetWorld();
		if (!world)
			return null;
		return HGN_FrameSamplerSystem.Cast(world.FindSystem(HGN_FrameSamplerSystem));
	}

	//------------------------------------------------------------------------------------------------
	//! A client minute, from HGN's RPC in SCR_PlayerController.
	void OnClientMinute(int playerId, int seconds, int frames, int worstMs, int n50, int n100, int low, int memMB)
	{
		if (m_Clients)
			m_Clients.OnClientMinute(playerId, seconds, frames, worstMs, n50, n100, low, memMB);
	}

	//------------------------------------------------------------------------------------------------
	//! A client's own connection in its minute, from HGN's RPC in SCR_PlayerController.
	void OnClientNet(int playerId, int rtt, int rttMax, int loss, int lossMax)
	{
		if (m_Clients)
			m_Clients.OnClientNet(playerId, rtt, rttMax, loss, lossMax);
	}

	//------------------------------------------------------------------------------------------------
	//! One line per loaded addon, so Muninn can map the addon IDs (names) the engine uses to GUIDs, also when the
	//! gproj lines are missing. Once at start; the array lives only in this call.
	protected void PrintModset()
	{
		int start = System.GetTickCount();
		array<string> guids = {};
		GameProject.GetLoadedAddons(guids);
		foreach (string guid : guids)
		{
			PrintFormat("HGN %1 addon guid=%2 id=%3 vanilla=%4", HGN_FORMAT, guid, GameProject.GetAddonID(guid),
				GameProject.IsVanillaAddon(guid), level: LogLevel.NORMAL);
		}
		m_iSelfMs += System.GetTickCount() - start;
	}

	//------------------------------------------------------------------------------------------------
	override event protected void OnCleanup()
	{
		// OnCleanup also runs when the game failed to start and OnInit never ran (test server, 6 December 2026: the
		// port was taken, "Unable to initialize the game", then a NULL pointer here).
		if (m_Events)
			m_Events.Unsubscribe();
		if (m_Clients)
			m_Clients.Unsubscribe();

		// include the unfinished minute
		float worst = m_fSessionWorstMs;
		if (m_fMinuteWorstMs > worst)
			worst = m_fMinuteWorstMs;

		Print(string.Format("HGN %1 stop s=%2 frames=%3 worst=%4", HGN_FORMAT,
			Math.Round((m_fSessionMs + m_fMinuteMs) / 1000), m_iSessionFrames + m_iMinuteFrames, worst), LogLevel.NORMAL);
	}

	//------------------------------------------------------------------------------------------------
	//! Keep measuring while the game is paused (a dedicated server does not pause, a listen server might).
	override event bool ShouldBePaused()
	{
		return false;
	}

	//------------------------------------------------------------------------------------------------
	override event protected void OnUpdatePoint(WorldUpdatePointArgs args)
	{
		int now = System.GetTickCount();
		if (m_iLastTick == 0)
		{
			m_iFirstTick = now;
			m_iLastTick = now;
			BaseWorld world = GetGame().GetWorld();
			if (world)
				m_fMinuteWorldStart = world.GetWorldTime();
			return;
		}
		float ms = now - m_iLastTick;
		m_iLastTick = now;
#ifdef HGN_NETCAL
		m_NetCal.ServerTick(now);
#endif

		m_iSecondFrames++;
		m_fSecondMs += ms;
		if (ms > m_fSecondWorstMs)
			m_fSecondWorstMs = ms;

		m_iMinuteFrames++;
		m_fMinuteMs += ms;
		if (ms > m_fMinuteWorstMs)
			m_fMinuteWorstMs = ms;

		if (ms >= HGN_SLOW_FRAME_MS)
		{
			m_fMinuteT33 += ms;
			if (ms >= HGN_LONG_FRAME_MS)
			{
				m_iMinuteLong++;
				m_fMinuteT50 += ms;
				if (ms >= HGN_HITCH_FRAME_MS)
				{
					m_iMinuteHitch++;
					m_fMinuteT100 += ms;
				}
			}
		}

		m_Events.EndFrame(DetectHitch(now, ms), now - m_iFirstTick >= HGN_WARMUP_MS);
		if (m_Census)
			m_iSelfMs += m_Census.Tick(now);

		if (m_fSecondMs >= 1000)
			CloseSecond();

		if (m_bEventOpen && now - m_iEventStartTick >= HGN_EVENT_MS)
			CloseEvent(now);

		if (m_fMinuteMs >= HGN_MINUTE_MS)
			CloseMinute();

#ifdef HGN_TEST
		m_TestStall.Tick(now - m_iFirstTick);
#endif
	}

	//------------------------------------------------------------------------------------------------
	//! Compares the frame with the baseline, opens or extends a hitch event, or updates the baseline.
	//! Returns 0 for a frame outside an event, 1 for the first frame of a new event, 2 for a further hitch frame.
	protected int DetectHitch(int now, float ms)
	{
		if (m_fBaseMs == 0)
			m_fBaseMs = ms;

		float threshold = Math.Max(HGN_HITCH_FRAME_MS, HGN_HITCH_FACTOR * m_fBaseMs);
		if (ms < threshold)
		{
			m_fBaseMs += HGN_BASE_WEIGHT * (ms - m_fBaseMs);
			return 0;
		}

		if (now - m_iFirstTick < HGN_WARMUP_MS || !m_Config.m_bHitches)
			return 0;

		if (m_bEventOpen)
		{
			m_iEventFrames++;
			if (ms > m_fEventWorstMs)
				m_fEventWorstMs = ms;
			return 2;
		}

		// hitch frames in the cooldown after an event still count in n50/n100 of the minute line
		if (now < m_iCooldownUntilTick)
			return 0;

		m_bEventOpen = true;
		m_iEventStartTick = now;
		m_iCooldownUntilTick = now + HGN_EVENT_COOLDOWN_MS;
		m_iEventFrames = 1;
		m_fEventWorstMs = ms;
		m_fEventBaseMs = m_fBaseMs;
		m_iMinuteEvents++;
		if (m_Census)
			m_Census.Request("hitch");

		m_iEventPlayers = -1;
		PlayerManager players = GetGame().GetPlayerManager();
		if (players)
			m_iEventPlayers = players.GetPlayerCount();

		// Active AI characters (the AI budget, scripts/Game/generated/AI/AIWorld.c:18-19). Test server with a spawned
		// rifle squad, 5 December 2026: 6, the same as AIChar in -logStats; AI there (14) also counts groups and other
		// agents (AIWorld.GetAIAgents).
		m_iEventAI = -1;
		AIWorld aiWorld = GetGame().GetAIWorld();
		if (aiWorld)
			m_iEventAI = aiWorld.GetCurrentNumOfActiveAIs();

#ifdef HGN_TEST
		// Which AI count does what? AIWorld.GetAIAgents and AIGroup : AIAgent: scripts/Game/generated/AI/AIWorld.c:26,
		// scripts/Game/generated/AI/AIGroup.c:16; AIAgent.GetControlledEntity: scripts/Game/generated/AI/AIAgent.c:18.
		if (aiWorld)
		{
			aiWorld.GetAIAgents(m_aTestAgents);
			int groups, controlled;
			foreach (AIAgent agent : m_aTestAgents)
			{
				if (AIGroup.Cast(agent))
					groups++;
				else if (agent && agent.GetControlledEntity())
					controlled++;
			}
			PrintFormat("HGN test ai active=%1 limit=%2 agents=%3 groups=%4 controlled=%5", m_iEventAI,
				aiWorld.GetLimitOfActiveAIs(), m_aTestAgents.Count(), groups, controlled, level: LogLevel.NORMAL);
			m_aTestAgents.Clear();
		}
#endif
		return 1;
	}

	//------------------------------------------------------------------------------------------------
	//! Ends the event window and prints the hitch line, unless the hourly limit is reached.
	protected void CloseEvent(int now)
	{
		m_bEventOpen = false;
		if (m_iHourLines >= HGN_HITCH_LINES_PER_HOUR)
		{
			m_iMinuteSuppressed++;
			return;
		}
		m_iHourLines++;

		int start = System.GetTickCount();

		// the seconds before the hitch plus the seconds of the event window, oldest first
		int count = HGN_HITCH_SECONDS_BEFORE + HGN_EVENT_MS / 1000;
		if (count > m_iRingCount)
			count = m_iRingCount;

		string worstList;
		string framesList;
		for (int i = 0; i < count; i++)
		{
			int index = (m_iRingHead - count + i + HGN_RING_SECONDS) % HGN_RING_SECONDS;
			if (i > 0)
			{
				worstList += ",";
				framesList += ",";
			}
			worstList += ((int)m_aRingWorstMs[index]).ToString();
			framesList += m_aRingFrames[index].ToString();
		}

		string line = string.Format("HGN %1 hitch delay=%2 ms=%3 n=%4 base=%5 players=%6 ai=%7", HGN_FORMAT,
			now - m_iEventStartTick, (int)m_fEventWorstMs, m_iEventFrames, m_fEventBaseMs.ToString(lenDec: 1),
			m_iEventPlayers, m_iEventAI);
		line += " worst=" + worstList + " frames=" + framesList + m_Events.EventFields();
		PrintFormat("%1", line, level: LogLevel.NORMAL);

		m_iSelfMs += System.GetTickCount() - start;
	}

	//------------------------------------------------------------------------------------------------
	//! Stores the finished second in the ring buffer. A frame longer than one second closes just one second.
	protected void CloseSecond()
	{
		m_aRingWorstMs[m_iRingHead] = m_fSecondWorstMs;
		m_aRingFrames[m_iRingHead] = m_iSecondFrames;
		m_iRingHead = (m_iRingHead + 1) % HGN_RING_SECONDS;
		if (m_iRingCount < HGN_RING_SECONDS)
			m_iRingCount++;

		m_fSecondMs = 0;
		m_iSecondFrames = 0;
		m_fSecondWorstMs = 0;
		m_Events.CloseSecond();
		m_Clients.TrySubscribe();
		int start = System.GetTickCount();
		m_Net.Second(start);
		m_iSelfMs += System.GetTickCount() - start;
	}

	//------------------------------------------------------------------------------------------------
	//! Prints the server's name once. Huginn takes it from huginn.json ("serverName") at the start: on the live
	//! server (config mode, registered with the backend) ServerInfo.GetName() stayed empty for ten minutes
	//! (8 December 2026); vanilla reads it only in client menus and the HUD
	//! (scripts/Game/UI/HUD/StatsPanel/SCR_StatsPanel_ServerName.c:5,13). Without a configured name Huginn still tries
	//! ChimeraGame.GetServerInfo (scripts/Game/generated/ChimeraGame.c:67) and ServerInfo.GetName
	//! (scripts/Game/generated/ServerInfo.c:12) with each minute line, for hosts where it has a value.
	//! Muninn shows the name in report.txt and on the page, not in findings.json.
	protected void PrintServerInfo()
	{
		ServerInfo info = GetGame().GetServerInfo();
		if (info)
			PrintServer(info.GetName());
	}

	//------------------------------------------------------------------------------------------------
	protected void PrintServer(string name)
	{
		if (name.IsEmpty())
			return;
		// one line, no quotes inside the quoted value (string.Replace works in place, as in
		// scripts/WorkbenchGame/ScriptEditor/SCR_DoxygenFillerPlugin.c:478)
		name.Replace("\"", "'");
		name.Replace("\n", " ");
		name.Replace("\r", " ");
		PrintFormat("HGN %1 server name=\"%2\"", HGN_FORMAT, name, level: LogLevel.NORMAL);
		m_bServerPrinted = true;
	}

	//------------------------------------------------------------------------------------------------
	//! Prints the minute summary and starts the next minute.
	//! System.GetTickCount() has whole milliseconds only, so the cost per frame (microseconds) cannot be measured;
	//! self covers the hitch lines, the entity census, the connection stats and the previous minute line, the only
	//! places where Huginn does more than arithmetic.
	protected void CloseMinute()
	{
		int start = System.GetTickCount();

		m_fSessionMs += m_fMinuteMs;
		m_iSessionFrames += m_iMinuteFrames;
		if (m_fMinuteWorstMs > m_fSessionWorstMs)
			m_fSessionWorstMs = m_fMinuteWorstMs;

		string line = string.Format("HGN %1 min s=%2 frames=%3 worst=%4 n50=%5 n100=%6 hitches=%7 self=%8", HGN_FORMAT,
			Math.Round(m_fMinuteMs / 1000), m_iMinuteFrames, m_fMinuteWorstMs, m_iMinuteLong, m_iMinuteHitch,
			m_iMinuteEvents, m_iSelfMs);

		line += string.Format(" t33=%1 t50=%2 t100=%3", Math.Round(m_fMinuteT33), Math.Round(m_fMinuteT50),
			Math.Round(m_fMinuteT100));

		// Game time against wall time: one frame advances the world by 100 ms at most, so longer frames slow the
		// game down (Ben's -maxFPS lab, 12 December 2026: world/wall 0.7 at 6.9 FPS).
		BaseWorld world = GetGame().GetWorld();
		if (world)
		{
			float worldNow = world.GetWorldTime();
			if (m_fMinuteWorldStart >= 0 && m_fMinuteMs > 0)
				line += " world=" + ((worldNow - m_fMinuteWorldStart) / m_fMinuteMs).ToString(lenDec: 3);
			m_fMinuteWorldStart = worldNow;
		}

		AIWorld aiWorld = GetGame().GetAIWorld();
		if (aiWorld)
			line += " ai=" + aiWorld.GetCurrentNumOfActiveAIs();

		if (m_iMinuteSuppressed > 0)
			line += " hsup=" + m_iMinuteSuppressed;

		// System.MemoryAllocationKB() returned 0 on the Linux dedicated server (test server, 5 December 2026) and a
		// value on ArmaReforgerServerDiag (6 December 2026): only the diag builds count it. -logStats has the memory.
		int memKB = System.MemoryAllocationKB();
		if (memKB > 0)
			line += " mem=" + memKB;
		line += m_Events.MinuteField();

		// Print(variable) logs "string line = '...'"; PrintFormat logs the text itself
		// (as in scripts/Autotest/WorkbenchGame/TestFramework/SCR_AutotestConfigValidationPlugin.c:44).
		PrintFormat("%1", line, level: LogLevel.NORMAL);
		if (!m_bServerPrinted)
			PrintServerInfo();
		m_Net.Minute();

		m_fMinuteMs = 0;
		m_iMinuteFrames = 0;
		m_fMinuteWorstMs = 0;
		m_iMinuteLong = 0;
		m_iMinuteHitch = 0;
		m_iMinuteEvents = 0;
		m_iMinuteSuppressed = 0;
		m_fMinuteT33 = 0;
		m_fMinuteT50 = 0;
		m_fMinuteT100 = 0;

		m_iMinuteCount++;
		if (m_iMinuteCount % 60 == 0)
			m_iHourLines = 0;

		// this minute line counts towards the next minute's self
		m_iSelfMs = System.GetTickCount() - start;
	}
}
