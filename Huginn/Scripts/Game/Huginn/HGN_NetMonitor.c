//! Huginn (Ravens): every player's connection as the server sees it, read once a second from the engine's connection
//! stats. Nothing comes from the clients: the server knows its connections anyway (-logStats prints the same values
//! as a snapshot per connection index). huginn.json "net" switches it off.
//!
//! Lines (read by Muninn):
//!   HGN 1 net id=3 s=60 rtt=21 rttmax=53 loss=0.4 lossmax=18 lossy=3 spikes=1
//!     per player and minute: s seconds measured, rtt mean and rttmax worst round trip in ms, loss mean and lossmax
//!     worst share in % of the server's packets to that player that were lost or late, lossy seconds with 5 % or
//!     more, spikes seconds with a round trip spike (2x the player's own baseline and 100 ms more)
//!   HGN 1 netwide players=8 spiking=6 lossy=2 rttmax=420 lossmax=12
//!     a second in which at least half of 3 or more players had a spike or lost 5 % or more at once: a cause they
//!     share (the host's network or the route to it; a server frame hitch alone does not raise the round trip).
//!     At most one line per 10 s and 30 per hour; more are counted (wsup= in the minute's first net line)
//! The id is the session's player ID, as in the player and client lines; no names.
//!
//! What the values mean was calibrated on the test server on 7 December 2026 (docs/DESIGN.md "Network calibration"):
//! loss covers the server -> client direction only (the client's way up is in its client line), late or reordered
//! packets count as lost, the round trip is the full round trip, a frame hitch does not raise it.
//!
//! Cost: once a second one stats call per player and a few additions; one line per player and minute.
//!
//! APIs (data007):
//! - Replication.GetConnectionStats(RplIdentity), RplConnectionStats.GetRoundTripTimeInMs(), .GetPacketLoss() (0..1):
//!   scripts/Game/UI/HUD/StatsPanel/SCR_StatsPanel_Latency.c:6-8, SCR_StatsPanel_PacketLoss.c:6-8; for remote
//!   identities on the server checked on 7 December 2026 (null in the first second after a join)
//! - PlayerManager.GetPlayers: scripts/Game/generated/Network/PlayerManager.c:30, GetPlayerController: :56,
//!   PlayerController.GetRplIdentity: scripts/Game/generated/Player/PlayerController.c:55
//! - map<int, ref T> with Insert and foreach (key, value): scripts/Game/GameMode/Respawn/SCR_RespawnTimerComponent.c:17,
//!   34, 61
//! - float.ToString(lenDec: 1): scripts/Game/UserActions/SCR_CampaignBuildingBuildUserAction.c:230
class HGN_NetPlayer
{
	int m_iSeconds;
	float m_fRttSum;
	float m_fRttMax;
	float m_fLossSum;
	float m_fLossMax;
	int m_iLossy;
	int m_iSpikes;
	int m_iSeen;    // seconds with stats since the join, for the baseline's warm-up
	float m_fBase;  // round trip baseline: moving average over the seconds without a spike
}

class HGN_NetMonitor
{
	protected static const float HGN_SPIKE_FACTOR = 2;
	protected static const float HGN_SPIKE_MS = 100;
	protected static const float HGN_LOSSY = 0.05;    // share of lost packets from which a second counts as lossy
	protected static const float HGN_BASE_ALPHA = 0.05;
	protected static const int HGN_BASE_WARMUP = 10;   // seconds before spikes are judged
	protected static const int HGN_WIDE_MIN = 3;
	protected static const int HGN_WIDE_GAP_MS = 10000;
	protected static const int HGN_WIDE_PER_HOUR = 30;

	protected int m_iFormat;
	protected bool m_bOn;
	protected ref map<int, ref HGN_NetPlayer> m_mPlayers = new map<int, ref HGN_NetPlayer>();
	protected ref array<int> m_aIds = {};
	protected int m_iLastWide;
	protected int m_iHourStart;
	protected int m_iHourWide;
	protected int m_iWideSuppressed;

	//------------------------------------------------------------------------------------------------
	void HGN_NetMonitor(int format, bool on)
	{
		m_iFormat = format;
		m_bOn = on;
	}

	//------------------------------------------------------------------------------------------------
	//! Once a second, from HGN_FrameSamplerSystem.CloseSecond.
	void Second(int now)
	{
		if (!m_bOn || !Replication.IsRunning())
			return;
		PlayerManager pm = GetGame().GetPlayerManager();
		if (!pm)
			return;

		pm.GetPlayers(m_aIds);
		int players, spiking, lossy;
		float rttMax, lossMax;
		foreach (int id : m_aIds)
		{
			PlayerController pc = pm.GetPlayerController(id);
			if (!pc)
				continue;
			RplConnectionStats stats = Replication.GetConnectionStats(pc.GetRplIdentity());
			if (!stats)
				continue; // the first second after a join

			HGN_NetPlayer p;
			if (!m_mPlayers.Find(id, p))
			{
				p = new HGN_NetPlayer();
				m_mPlayers.Insert(id, p);
			}
			float rtt = stats.GetRoundTripTimeInMs();
			float loss = stats.GetPacketLoss();

			p.m_iSeconds++;
			p.m_fRttSum += rtt;
			p.m_fLossSum += loss;
			if (rtt > p.m_fRttMax)
				p.m_fRttMax = rtt;
			if (loss > p.m_fLossMax)
				p.m_fLossMax = loss;

			bool spike = p.m_iSeen >= HGN_BASE_WARMUP && rtt >= HGN_SPIKE_FACTOR * p.m_fBase && rtt >= p.m_fBase + HGN_SPIKE_MS;
			if (p.m_iSeen == 0)
				p.m_fBase = rtt;
			else if (!spike)
				p.m_fBase += HGN_BASE_ALPHA * (rtt - p.m_fBase);
			p.m_iSeen++;

			players++;
			if (spike)
			{
				p.m_iSpikes++;
				spiking++;
				if (rtt > rttMax)
					rttMax = rtt;
			}
			if (loss >= HGN_LOSSY)
			{
				p.m_iLossy++;
				lossy++;
				if (loss > lossMax)
					lossMax = loss;
			}
		}

		if (players < HGN_WIDE_MIN || (2 * spiking < players && 2 * lossy < players))
			return;
		if (now - m_iHourStart >= 3600000)
		{
			m_iHourStart = now;
			m_iHourWide = 0;
		}
		if ((m_iLastWide != 0 && now - m_iLastWide < HGN_WIDE_GAP_MS) || m_iHourWide >= HGN_WIDE_PER_HOUR)
		{
			m_iWideSuppressed++;
			return;
		}
		m_iLastWide = now;
		m_iHourWide++;
		PrintFormat("HGN %1 netwide players=%2 spiking=%3 lossy=%4 rttmax=%5 lossmax=%6", m_iFormat, players, spiking,
			lossy, Math.Round(rttMax), Math.Round(lossMax * 100), level: LogLevel.NORMAL);
	}

	//------------------------------------------------------------------------------------------------
	//! Once a minute, from HGN_FrameSamplerSystem.CloseMinute: one line per player with values, then the next minute.
	//! Players without a value this minute (they left) are dropped.
	void Minute()
	{
		if (!m_bOn)
			return;
		m_aIds.Clear();
		bool first = true;
		foreach (int id, HGN_NetPlayer p : m_mPlayers)
		{
			if (p.m_iSeconds == 0)
			{
				m_aIds.Insert(id);
				continue;
			}
			float n = p.m_iSeconds;
			string line = string.Format("HGN %1 net id=%2 s=%3 rtt=%4 rttmax=%5 loss=%6 lossmax=%7 lossy=%8 spikes=%9",
				m_iFormat, id, p.m_iSeconds, Math.Round(p.m_fRttSum / n), Math.Round(p.m_fRttMax),
				(100 * p.m_fLossSum / n).ToString(lenDec: 1), Math.Round(100 * p.m_fLossMax), p.m_iLossy, p.m_iSpikes);
			if (first && m_iWideSuppressed > 0)
			{
				line += " wsup=" + m_iWideSuppressed;
				m_iWideSuppressed = 0;
			}
			first = false;
			PrintFormat("%1", line, level: LogLevel.NORMAL);

			p.m_iSeconds = 0;
			p.m_fRttSum = 0;
			p.m_fRttMax = 0;
			p.m_fLossSum = 0;
			p.m_fLossMax = 0;
			p.m_iLossy = 0;
			p.m_iSpikes = 0;
		}
		foreach (int gone : m_aIds)
		{
			m_mPlayers.Remove(gone);
		}
	}
}
