#ifdef HGN_NETCAL
//! Test only: the network calibration (tools/netcal.sh). Compiled only with -scrDefine HGN_NETCAL; without it this
//! file is empty. Never use HGN_NETCAL on a live server.
//!
//! Once a second it logs the engine's connection stats: on the server for every player's connection
//! ("HGN netcal srv"), on a client for its own connection ("HGN netcal cli"). tools/netcal.sh adds packet loss and
//! delay in steps with tc netem; comparing the steps with these lines and the -logStats PktLoss/Rtt tells what the
//! numbers mean. While the file $profile:hgn_netcal_stall exists the server holds one frame of HGN_STALL_MS every
//! 10 s, to see whether a server hitch shows as round trip on the clients.
//!
//! APIs:
//! - Replication.GetConnectionStats(RplIdentity), RplConnectionStats.GetRoundTripTimeInMs(), .GetPacketLoss()
//!   (0..1, the HUD shows Math.Ceil(value * 100) %): scripts/Game/UI/HUD/StatsPanel/SCR_StatsPanel_Latency.c:6-8,
//!   SCR_StatsPanel_PacketLoss.c:6-8, used there only with RplIdentity.Local() (SCR_StatsPanelBase.c:80).
//!   On the server it works for remote identities from the second after the join (checked 7 December 2026,
//!   docs/DESIGN.md "Network calibration").
//! - PlayerManager.GetPlayers(out array<int>): scripts/Game/generated/Network/PlayerManager.c:30;
//!   GetPlayerController(int): PlayerManager.c:56; PlayerController.GetRplIdentity(): generated/Player/PlayerController.c:55
//!   (used for every player in scripts/Game/GameMode/SCR_BaseGameMode.c:907).
//! - FileIO.FileExists: scripts/Game/Helpers/SCR_FileIOHelper.c:20.
class HGN_NetCal
{
	protected static const int HGN_EVERY_MS = 1000;
	protected static const int HGN_STALL_EVERY_MS = 10000;
	protected static const int HGN_STALL_MS = 400;
	protected static const string HGN_STALL_FILE = "$profile:hgn_netcal_stall";

	protected int m_iNextMs;
	protected int m_iNextStallMs;
	protected ref array<int> m_aPlayers = {};

	//------------------------------------------------------------------------------------------------
	//! Server: called once per frame by HGN_FrameSamplerSystem.
	void ServerTick(int now)
	{
		if (now < m_iNextMs)
			return;
		m_iNextMs = now + HGN_EVERY_MS;

		PlayerManager pm = GetGame().GetPlayerManager();
		if (pm)
		{
			pm.GetPlayers(m_aPlayers);
			foreach (int id : m_aPlayers)
			{
				PlayerController pc = pm.GetPlayerController(id);
				if (!pc)
				{
					PrintFormat("HGN netcal srv id=%1 controller=none", id, level: LogLevel.NORMAL);
					continue;
				}
				RplConnectionStats stats = Replication.GetConnectionStats(pc.GetRplIdentity());
				if (!stats)
				{
					PrintFormat("HGN netcal srv id=%1 stats=none", id, level: LogLevel.NORMAL);
					continue;
				}
				PrintFormat("HGN netcal srv id=%1 rtt=%2 loss=%3", id, stats.GetRoundTripTimeInMs(), stats.GetPacketLoss(), level: LogLevel.NORMAL);
			}
		}

		if (now < m_iNextStallMs || !FileIO.FileExists(HGN_STALL_FILE))
			return;
		m_iNextStallMs = now + HGN_STALL_EVERY_MS;
		PrintFormat("HGN netcal stall ms=%1", HGN_STALL_MS, level: LogLevel.NORMAL);
		int end = System.GetTickCount() + HGN_STALL_MS;
		while (System.GetTickCount() < end)
		{
		}
	}

	//------------------------------------------------------------------------------------------------
	//! Client: called once per frame by HGN_ClientProbeSystem, whatever the player's setting (test only).
	void ClientTick(int now)
	{
		if (now < m_iNextMs || !Replication.IsRunning() || Replication.IsServer())
			return;
		m_iNextMs = now + HGN_EVERY_MS;
		RplConnectionStats stats = Replication.GetConnectionStats(RplIdentity.Local());
		if (!stats)
		{
			Print("HGN netcal cli stats=none", LogLevel.NORMAL);
			return;
		}
		PrintFormat("HGN netcal cli rtt=%1 loss=%2", stats.GetRoundTripTimeInMs(), stats.GetPacketLoss(), level: LogLevel.NORMAL);
	}
}
#endif
