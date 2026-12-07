//! Huginn (Ravens), server side of the opt-in client probe (concept 1b): one line per joining player with the
//! platform, and one line per client minute that a player's game sent (HGN_ClientProbeSystem, only when the player
//! switched it on in the options). The server checks every report before it writes it; the client only measures.
//!
//! Lines (read by Muninn):
//!   HGN 1 player id=3 plat=STEAM                       (every join, also without the client setting; no names)
//!   HGN 1 client id=3 plat=STEAM s=60 frames=3540 worst=48 n50=0 n100=0 low=52 [mem=6120] [drop=1]
//!     [rtt=24 rttmax=61 uloss=0.3 ulossmax=4]
//!     s: measured seconds, frames: frames in them, worst: longest frame in ms, n50/n100: frames of at least 50/100 ms,
//!     low: fewest frames in one full second, mem: the client's memory in MB (only when the client reports it),
//!     drop: reports of this player refused since the last line (too early or out of range)
//!     [rtt=24 rttmax=61 uloss=0.3 ulossmax=4]: the client's own connection, mean and worst round trip in ms and the
//!     mean and worst share in % of its packets to the server lost or late (the direction the server's net line
//!     cannot see; docs/DESIGN.md "Network calibration")
//! The id is the session's player ID (PlayerController.GetPlayerId), not an identity; Muninn shows pseudonyms.
//!
//! Cost: nothing per frame. One map entry per connected player, one check and at most one line per player and
//! minute.
//!
//! APIs (data007):
//! - SCR_BaseGameMode.GetOnPlayerConnected/GetOnPlayerDisconnected: see HGN_EventCounter
//! - PlayerManager.GetPlatformKind(int): scripts/Game/generated/Network/PlayerManager.c:58; enum values as in
//!   SCR_Global.GetPlatformName, scripts/Game/Global/Functions.c:36-52
//! - map<int, int> Set/Find/Remove: scripts/Game/Groups/SCR_GroupsManagerComponent.c:65, 188, 1150
class HGN_ClientHub
{
	//! A player may report once per HGN_MIN_GAP_MS; the client sends every 60 s of measured frame time.
	protected static const int HGN_MIN_GAP_MS = 50000;

	protected int m_iFormat;
	protected bool m_bAccept; // huginn.json "clients"
	protected SCR_BaseGameMode m_GameMode;

	//! Tick of the last accepted report and number of refused reports per player ID.
	protected ref map<int, int> m_mLastTick = new map<int, int>();
	protected ref map<int, int> m_mDropped = new map<int, int>();
	//! The connection fields a player's game sent before its minute report, until that report comes.
	protected ref map<int, string> m_mNet = new map<int, string>();

	//------------------------------------------------------------------------------------------------
	void HGN_ClientHub(int format, bool accept)
	{
		m_iFormat = format;
		m_bAccept = accept;
	}

	//------------------------------------------------------------------------------------------------
	//! Subscribes once the game mode exists; called once per second by the sampler.
	void TrySubscribe()
	{
		if (m_GameMode)
			return;
		m_GameMode = SCR_BaseGameMode.Cast(GetGame().GetGameMode());
		if (!m_GameMode)
			return;
		m_GameMode.GetOnPlayerConnected().Insert(OnPlayerConnected);
		m_GameMode.GetOnPlayerDisconnected().Insert(OnPlayerDisconnected);
	}

	//------------------------------------------------------------------------------------------------
	void Unsubscribe()
	{
		if (!m_GameMode)
			return;
		m_GameMode.GetOnPlayerConnected().Remove(OnPlayerConnected);
		m_GameMode.GetOnPlayerDisconnected().Remove(OnPlayerDisconnected);
	}

	//------------------------------------------------------------------------------------------------
	protected void OnPlayerConnected(int playerId)
	{
		// The platform is known this early (join test 6 December 2026: plat=STEAM); the client lines repeat it.
		PrintFormat("HGN %1 player id=%2 plat=%3", m_iFormat, playerId, Platform(playerId), level: LogLevel.NORMAL);
	}

	//------------------------------------------------------------------------------------------------
	protected void OnPlayerDisconnected(int playerId, KickCauseCode cause, int timeout)
	{
		m_mLastTick.Remove(playerId);
		m_mDropped.Remove(playerId);
		m_mNet.Remove(playerId);
	}

	//------------------------------------------------------------------------------------------------
	//! A client's own connection (HGN modded SCR_PlayerController): round trip in ms, loss in per mille. Checked,
	//! then kept for the player's next client line; a second report before that replaces the first.
	void OnClientNet(int playerId, int rtt, int rttMax, int loss, int lossMax)
	{
		if (!m_bAccept || playerId <= 0)
			return;
		if (rtt < 0 || rtt > 60000 || rttMax < rtt || rttMax > 60000 || loss < 0 || loss > 1000 || lossMax < loss
			|| lossMax > 1000)
		{
			Drop(playerId);
			return;
		}
		float up = loss / 10.0;
		m_mNet.Set(playerId, string.Format(" rtt=%1 rttmax=%2 uloss=%3 ulossmax=%4", rtt, rttMax, up.ToString(lenDec: 1),
			Math.Round(lossMax / 10.0)));
	}

	//------------------------------------------------------------------------------------------------
	//! A client minute from the player's own controller (HGN modded SCR_PlayerController). Checked here, never trusted.
	void OnClientMinute(int playerId, int seconds, int frames, int worstMs, int n50, int n100, int low, int memMB)
	{
		if (!m_bAccept || playerId <= 0)
			return;

		int now = System.GetTickCount();
		int last;
		if (m_mLastTick.Find(playerId, last) && now - last < HGN_MIN_GAP_MS)
		{
			Drop(playerId);
			return;
		}

		bool valid = seconds >= 30 && seconds <= 120 && frames >= 0 && frames <= seconds * 1000 && worstMs >= 0
			&& worstMs <= 600000 && n50 >= 0 && n50 <= frames && n100 >= 0 && n100 <= n50 && low >= 0 && low <= 1000
			&& memMB >= 0 && memMB <= 1048576;
		if (!valid)
		{
			Drop(playerId);
			return;
		}

		m_mLastTick.Set(playerId, now);
		string line = string.Format("HGN %1 client id=%2 plat=%3 s=%4 frames=%5 worst=%6 n50=%7 n100=%8 low=%9",
			m_iFormat, playerId, Platform(playerId), seconds, frames, worstMs, n50, n100, low);
		if (memMB > 0)
			line += " mem=" + memMB;
		string net;
		if (m_mNet.Find(playerId, net))
		{
			line += net;
			m_mNet.Remove(playerId);
		}
		int dropped;
		if (m_mDropped.Find(playerId, dropped) && dropped > 0)
		{
			line += " drop=" + dropped;
			m_mDropped.Set(playerId, 0);
		}
		PrintFormat("%1", line, level: LogLevel.NORMAL);
	}

	//------------------------------------------------------------------------------------------------
	protected void Drop(int playerId)
	{
		int dropped;
		m_mDropped.Find(playerId, dropped);
		m_mDropped.Set(playerId, dropped + 1);
	}

	//------------------------------------------------------------------------------------------------
	protected static string Platform(int playerId)
	{
		PlayerManager players = GetGame().GetPlayerManager();
		if (!players)
			return "UNKNOWN";
		switch (players.GetPlatformKind(playerId))
		{
			case PlatformKind.STEAM:
				return "STEAM";
			case PlatformKind.XBOX:
				return "XBOX";
			case PlatformKind.PSN:
				return "PSN";
			case PlatformKind.NONE:
				return "NONE";
		}
		return "UNKNOWN";
	}
}
