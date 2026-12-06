//! Huginn (Ravens): the player's own choice whether the game sends performance summaries to the server (client
//! probe, concept 1b). Off by default; changed in the Huginn tab of the options (HGN_SettingsSubMenu) and saved with
//! the game's user settings.
//!
//! APIs: ModuleGameSettings with [Attribute] fields as in scripts/Game/Global/SCR_GameplaySettings.c:9-14; no
//! registration needed (CSI's CSI_GameSettings, COALITIONSquadInterface pak, Scripts/Game/Core/Enums &
//! Containers/CSI_Settings.c:10, is only declared); read with GetGame().GetGameUserSettings().GetModule(...) and
//! BaseContainer.Get as in scripts/Game/Global/Functions.c:23-28.
class HGN_ClientSettings : ModuleGameSettings
{
	static const string HGN_MODULE = "HGN_ClientSettings";
	static const string HGN_SEND = "m_bSendPerf";

	[Attribute(defvalue: "false", uiwidget: UIWidgets.CheckBox, desc: "Send a performance summary (FPS, frame times) to the server once per minute.")]
	bool m_bSendPerf;

	//------------------------------------------------------------------------------------------------
	//! Whether the player switched the client probe on; false when the settings are not available.
	static bool IsSending()
	{
		BaseContainer settings = GetGame().GetGameUserSettings().GetModule(HGN_MODULE);
		if (!settings)
			return false;
		bool send;
		if (!settings.Get(HGN_SEND, send))
			return false;
		return send;
	}
}
