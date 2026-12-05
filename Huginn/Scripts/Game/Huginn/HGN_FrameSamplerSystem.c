//! Huginn (Ravens): measures every server frame and prints one summary line per minute into console.log.
//!
//! Lines (read by Muninn, format version HGN_FORMAT):
//!   HGN 1 start version=0.1.0
//!   HGN 1 min s=60 frames=3598 worst=124 n50=2 n100=1 self=0 [mem=185432]
//!   HGN 1 stop s=180 frames=10790 worst=124.3
//!
//! The mod only observes. Per frame it does a few additions and comparisons, no allocation, no logging.
//!
//! Frame time comes from the wall clock (System.GetTickCount between two frames, whole milliseconds), not from
//! args.GetTimeSliceSeconds(). Test server, 5 December 2026: the wall clock gave 85 ms where -logStats gave 87.3 ms
//! in the same second, while the time slice reported exactly 100.0 ms (likely the first frame after loading, which
//! -logStats does not cover; whether the engine caps the time slice at 0.1 s stays open). The wall clock follows
//! -logStats, so it is the measure.
//!
//! APIs, all used the same way in vanilla (data007):
//! - GameSystem, InitInfo, OnInit, OnCleanup, OnUpdatePoint, ShouldBePaused:
//!   scripts/Game/Systems/SCR_AmbientPatrolSystem.c
//! - ESystemPoint.Frame: scripts/Game/Systems/EffectManagerSystem.c:7
//! - System.MemoryAllocationKB(): scripts/Game/Network/NetworkedStats/Stats/SCR_MemoryNetworkedStat.c:31
//! - System.GetTickCount(): scripts/Game/Editor/Components/Editor/SCR_ServerInfoEditorComponent.c:21
//! - PrintFormat(..., level: LogLevel.NORMAL): scripts/Game/Global/SCR_SortedArray.c:167
//! The system must be listed in Configs/Systems/ChimeraSystemsConfig.conf (override in this addon).
class HGN_FrameSamplerSystem : GameSystem
{
	protected static const string HGN_VERSION = "0.1.0";
	protected static const int HGN_FORMAT = 1;

	//! Frames of this length or more count as long frames and as hitch frames, in ms.
	protected static const float HGN_LONG_FRAME_MS = 50;
	protected static const float HGN_HITCH_FRAME_MS = 100;

	//! Length of one summary, in ms of measured frame time.
	protected static const float HGN_MINUTE_MS = 60000;

	//! Per-second values of the last HGN_RING_SECONDS seconds, for the hitch context of the next step.
	protected static const int HGN_RING_SECONDS = 64;

	//! Tick count of the previous frame; 0 before the first frame.
	protected int m_iLastTick;

	// Current second
	protected float m_fSecondMs;
	protected int m_iSecondFrames;
	protected float m_fSecondWorstMs;

	// Ring buffer of finished seconds (allocated once in OnInit, fixed size)
	protected ref array<float> m_aRingWorstMs;
	protected ref array<int> m_aRingFrames;
	protected int m_iRingHead;

	// Current minute
	protected float m_fMinuteMs;
	protected int m_iMinuteFrames;
	protected float m_fMinuteWorstMs;
	protected int m_iMinuteLong;
	protected int m_iMinuteHitch;

	//! Time the previous summary took (building and printing the line), reported in the next line, in ms.
	protected int m_iSelfMs;

	// Whole session
	protected float m_fSessionMs;
	protected int m_iSessionFrames;
	protected float m_fSessionWorstMs;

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

		Print(string.Format("HGN %1 start version=%2", HGN_FORMAT, HGN_VERSION), LogLevel.NORMAL);
	}

	//------------------------------------------------------------------------------------------------
	// TODO(verify-api): does OnCleanup run when the dedicated server shuts down? Checked by the first server test.
	override event protected void OnCleanup()
	{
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
			m_iLastTick = now;
			return;
		}
		float ms = now - m_iLastTick;
		m_iLastTick = now;


		m_iSecondFrames++;
		m_fSecondMs += ms;
		if (ms > m_fSecondWorstMs)
			m_fSecondWorstMs = ms;

		m_iMinuteFrames++;
		m_fMinuteMs += ms;
		if (ms > m_fMinuteWorstMs)
			m_fMinuteWorstMs = ms;

		if (ms >= HGN_LONG_FRAME_MS)
		{
			m_iMinuteLong++;
			if (ms >= HGN_HITCH_FRAME_MS)
				m_iMinuteHitch++;
		}

		if (m_fSecondMs >= 1000)
			CloseSecond();

		if (m_fMinuteMs >= HGN_MINUTE_MS)
			CloseMinute();
	}

	//------------------------------------------------------------------------------------------------
	//! Stores the finished second in the ring buffer. A frame longer than one second closes just one second.
	protected void CloseSecond()
	{
		m_aRingWorstMs[m_iRingHead] = m_fSecondWorstMs;
		m_aRingFrames[m_iRingHead] = m_iSecondFrames;
		m_iRingHead = (m_iRingHead + 1) % HGN_RING_SECONDS;

		m_fSecondMs = 0;
		m_iSecondFrames = 0;
		m_fSecondWorstMs = 0;
	}

	//------------------------------------------------------------------------------------------------
	//! Prints the minute summary and starts the next minute.
	//! System.GetTickCount() has whole milliseconds only, so the cost per frame (microseconds) cannot be measured;
	//! self covers the summary work, which is the only place where Huginn does more than arithmetic.
	protected void CloseMinute()
	{
		int start = System.GetTickCount();

		m_fSessionMs += m_fMinuteMs;
		m_iSessionFrames += m_iMinuteFrames;
		if (m_fMinuteWorstMs > m_fSessionWorstMs)
			m_fSessionWorstMs = m_fMinuteWorstMs;

		string line = string.Format("HGN %1 min s=%2 frames=%3 worst=%4 n50=%5 n100=%6 self=%7", HGN_FORMAT,
			Math.Round(m_fMinuteMs / 1000), m_iMinuteFrames, m_fMinuteWorstMs, m_iMinuteLong, m_iMinuteHitch,
			m_iSelfMs);

		// System.MemoryAllocationKB() returned 0 on the Linux dedicated server (test server, 5 December 2026);
		// -logStats has the memory there. Only report it where it works.
		int memKB = System.MemoryAllocationKB();
		if (memKB > 0)
			line += " mem=" + memKB;

		// Print(variable) logs "string line = '...'"; PrintFormat logs the text itself
		// (as in scripts/Autotest/WorkbenchGame/TestFramework/SCR_AutotestConfigValidationPlugin.c:44).
		PrintFormat("%1", line, level: LogLevel.NORMAL);

		m_fMinuteMs = 0;
		m_iMinuteFrames = 0;
		m_fMinuteWorstMs = 0;
		m_iMinuteLong = 0;
		m_iMinuteHitch = 0;

		m_iSelfMs = System.GetTickCount() - start;
	}
}
