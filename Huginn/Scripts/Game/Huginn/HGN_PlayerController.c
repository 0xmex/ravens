//! Huginn (Ravens): the client probe's way to the server. The client calls HGN_SendClientMinute on its own player
//! controller, the engine delivers the RPC on the server's copy of that controller, so GetPlayerId() names the
//! sender and a client cannot report for somebody else. The server passes the values to HGN_ClientHub, which checks
//! and logs them.
//!
//! APIs:
//! - modded SCR_PlayerController with [RplRpc(RplChannel.Reliable, RplRcver.Server)] and Rpc(...): the same pattern
//!   in ACE Core (ACECoreDev pak, scripts/Game/ACE_Core/Player/SCR_PlayerController.c:2, 14, 18)
//! - PlayerController.GetPlayerId(): scripts/Game/generated/Player/PlayerController.c:54
//! - World.FindSystem: scripts/Game/Systems/SCR_AmbientPatrolSystem.c:117
modded class SCR_PlayerController
{
	//------------------------------------------------------------------------------------------------
	//! Called on the client, on its own controller.
	void HGN_SendClientMinute(int seconds, int frames, int worstMs, int n50, int n100, int low, int memMB)
	{
		Rpc(RpcAsk_HGN_ClientMinute, seconds, frames, worstMs, n50, n100, low, memMB);
	}

	//------------------------------------------------------------------------------------------------
	//! Called on the client before HGN_SendClientMinute: its own connection in the minute. A separate RPC because
	//! the minute RPC cannot take more parameters ("Too many parameters for 'Rpc' method" with 11, test server,
	//! 7 December 2026; 7 work).
	void HGN_SendClientNet(int rtt, int rttMax, int loss, int lossMax)
	{
		Rpc(RpcAsk_HGN_ClientNet, rtt, rttMax, loss, lossMax);
	}

	//------------------------------------------------------------------------------------------------
	[RplRpc(RplChannel.Reliable, RplRcver.Server)]
	protected void RpcAsk_HGN_ClientNet(int rtt, int rttMax, int loss, int lossMax)
	{
		HGN_FrameSamplerSystem sampler = HGN_FrameSamplerSystem.GetInstance();
		if (sampler)
			sampler.OnClientNet(GetPlayerId(), rtt, rttMax, loss, lossMax);
	}

	//------------------------------------------------------------------------------------------------
	[RplRpc(RplChannel.Reliable, RplRcver.Server)]
	protected void RpcAsk_HGN_ClientMinute(int seconds, int frames, int worstMs, int n50, int n100, int low, int memMB)
	{
		HGN_FrameSamplerSystem sampler = HGN_FrameSamplerSystem.GetInstance();
		if (sampler)
			sampler.OnClientMinute(GetPlayerId(), seconds, frames, worstMs, n50, n100, low, memMB);
	}
}
