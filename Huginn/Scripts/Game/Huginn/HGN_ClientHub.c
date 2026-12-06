//! Huginn (Ravens), server side of the opt-in client probe (concept 1b): one line per joining player with the
//! platform, and one line per client minute that a player's game sent (HGN_ClientProbeSystem, only when the player
//! switched it on in the options). The server checks every report before it writes it; the client only measures.
//!
//! Lines (read by Muninn):
//!   HGN 1 player id=3 plat=STEAM                       (every join, also without the client setting; no names)
//!   HGN 1 client id=3 plat=STEAM s=60 frames=3540 worst=48 n50=0 n100=0 low=52 [mem=6120] [drop=1]
//!     s: measured seconds, frames: frames in them, worst: longest frame in ms, n50/n100: frames of at least 50/100 ms,
//!     low: fewest frames in one full second, mem: the client's memory in MB (only when the client reports it),
//!     drop: reports of this player refused since the last line (too early or out of range)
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
		// TODO(verify-api): whether the platform is known this early; the client lines repeat it.
		PrintFormat("HGN %1 player id=%2 plat=%3", m_iFormat, playerId, Platform(playerId), level: LogLevel.NORMAL);
	}

	//------------------------------------------------------------------------------------------------
	protected void OnPlayerDisconnected(int playerId, KickCauseCode cause = KickCauseCode.NONE, int timeout = -1)
	{
		m_mLastTick.Remove(playerId);
		m_mDropped.Remove(playerId);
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
