//! Huginn (Ravens), client probe (concept 1b): measures the player's own frames and, only when the player switched it
//! on in the options (HGN_ClientSettings), sends one summary per minute to the server, which checks and logs it
//! (HGN_ClientHub). Nothing is shown or written on the client.
//!
//! Measured like the server sampler (HGN_FrameSamplerSystem): wall clock between two frames, whole milliseconds.
//! Per frame a few additions and comparisons, no allocation. One minute is 60 s of measured frame time; the first
//! HGN_WARMUP_MS after the world started are skipped (loading). The setting is read once per minute, so switching
//! it takes effect with the next summary.
//!
//! Sent: seconds, frames, longest frame (ms), frames of at least 50 and 100 ms, fewest frames in one full second,
//! memory in MB (0 when the engine reports none).
//!
//! APIs (data007):
//! - GameSystem on clients only: .SetLocation(ESystemLocation.Client) with ESystemPoint.Frame,
//!   scripts/Game/Systems/AnimateWidgetSystem.c:7-13
//! - Replication.IsRunning / IsServer: scripts/Game/UI/HUD/StatsPanel/SCR_StatsPanelBase.c:74-77 (a listen server's
//!   host is the server and sends nothing)
//! - GetGame().GetPlayerController(): scripts/Game/generated/ChimeraGame.c:16, cast to SCR_PlayerController as in
//!   scripts/Game/Character/CharacterCameraHandlerComponent.c:65
//! - System.MemoryAllocationKB(): scripts/Game/Network/NetworkedStats/Stats/SCR_MemoryNetworkedStat.c:31; 0 on the
//!   Linux dedicated server (5 December 2026) and on a Windows client under Proton (join test 6 December 2026: no
//!   mem field), but filled on ArmaReforgerServerDiag (6 December 2026: mem=194667 KB): it counts only in the diag
//!   builds on PC; a PlayStation client sends it (12 December 2026: mem=2762 to 2948). TODO(verify-api): native
//!   Windows and Xbox.
//! The client system runs from the join on (registered in ChimeraSystemsConfig.conf; join test 6 December 2026).
class HGN_ClientProbeSystem : GameSystem
{
	protected static const int HGN_WARMUP_MS = 30000;
	protected static const float HGN_MINUTE_MS = 60000;
	protected static const float HGN_LONG_FRAME_MS = 50;
	protected static const float HGN_HITCH_FRAME_MS = 100;

	protected int m_iFirstTick;
	protected int m_iLastTick;

	protected float m_fMinuteMs;
	protected int m_iMinuteFrames;
	protected float m_fMinuteWorstMs;
	protected int m_iMinuteLong;
	protected int m_iMinuteHitch;
	protected int m_iMinuteLow; // fewest frames in a full second of this minute, -1 before the first

	protected float m_fSecondMs;
	protected int m_iSecondFrames;

	// the own connection, once a second (client -> server loss is only visible here; docs/DESIGN.md "Network
	// calibration"); Replication.GetConnectionStats(RplIdentity.Local()) as in
	// scripts/Game/UI/HUD/StatsPanel/SCR_StatsPanel_Latency.c:6-8 and SCR_StatsPanelBase.c:80
	protected int m_iNetSeconds;
	protected float m_fRttSum;
	protected float m_fRttMax;
	protected float m_fLossSum;
	protected float m_fLossMax;
#ifdef HGN_NETCAL
	protected ref HGN_NetCal m_NetCal = new HGN_NetCal();
#endif

	//------------------------------------------------------------------------------------------------
	override static void InitInfo(WorldSystemInfo outInfo)
	{
		outInfo
			.SetAbstract(false)
			.SetLocation(ESystemLocation.Client)
			.AddPoint(ESystemPoint.Frame);
	}

	//------------------------------------------------------------------------------------------------
	override event protected void OnInit()
	{
		m_iMinuteLow = -1;
		HGN_ClientSettings.Restore();
	}

	//------------------------------------------------------------------------------------------------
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
			return;
		}
		float ms = now - m_iLastTick;
		m_iLastTick = now;
#ifdef HGN_NETCAL
		m_NetCal.ClientTick(now);
#endif
		if (now - m_iFirstTick < HGN_WARMUP_MS)
			return;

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

		m_iSecondFrames++;
		m_fSecondMs += ms;
		if (m_fSecondMs >= 1000)
		{
			if (m_iMinuteLow < 0 || m_iSecondFrames < m_iMinuteLow)
				m_iMinuteLow = m_iSecondFrames;
			m_fSecondMs = 0;
			m_iSecondFrames = 0;
			SampleConnection();
		}

		if (m_fMinuteMs >= HGN_MINUTE_MS)
			CloseMinute();
	}

	//------------------------------------------------------------------------------------------------
	protected void SampleConnection()
	{
		if (!Replication.IsRunning() || Replication.IsServer() || !HGN_ClientSettings.IsSending())
			return;
		RplConnectionStats stats = Replication.GetConnectionStats(RplIdentity.Local());
		if (!stats)
			return;
		float rtt = stats.GetRoundTripTimeInMs();
		float loss = stats.GetPacketLoss();
		m_iNetSeconds++;
		m_fRttSum += rtt;
		m_fLossSum += loss;
		if (rtt > m_fRttMax)
			m_fRttMax = rtt;
		if (loss > m_fLossMax)
			m_fLossMax = loss;
	}

	//------------------------------------------------------------------------------------------------
	protected void CloseMinute()
	{
		if (Replication.IsRunning() && !Replication.IsServer() && HGN_ClientSettings.IsSending())
		{
			SCR_PlayerController controller = SCR_PlayerController.Cast(GetGame().GetPlayerController());
			if (controller)
			{
				int low = m_iMinuteLow;
				if (low < 0)
					low = 0;
				int seconds = Math.Round(m_fMinuteMs / 1000);
				int worst = m_fMinuteWorstMs;
				// connection: mean and worst round trip in ms, mean and worst loss in per mille; -1 without values
				int rtt = -1;
				int rttMax = -1;
				int loss = -1;
				int lossMax = -1;
				if (m_iNetSeconds > 0)
				{
					rtt = Math.Round(m_fRttSum / m_iNetSeconds);
					rttMax = Math.Round(m_fRttMax);
					loss = Math.Round(1000 * m_fLossSum / m_iNetSeconds);
					lossMax = Math.Round(1000 * m_fLossMax);
				}
				if (m_iNetSeconds > 0)
					controller.HGN_SendClientNet(rtt, rttMax, loss, lossMax);
				controller.HGN_SendClientMinute(seconds, m_iMinuteFrames, worst, m_iMinuteLong, m_iMinuteHitch, low,
					System.MemoryAllocationKB() / 1024);
			}
		}

		m_fMinuteMs = 0;
		m_iMinuteFrames = 0;
		m_fMinuteWorstMs = 0;
		m_iMinuteLong = 0;
		m_iMinuteHitch = 0;
		m_iMinuteLow = -1;
		m_iNetSeconds = 0;
		m_fRttSum = 0;
		m_fRttMax = 0;
		m_fLossSum = 0;
		m_fLossMax = 0;
	}
}
