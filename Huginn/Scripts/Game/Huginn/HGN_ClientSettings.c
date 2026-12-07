//! Huginn (Ravens): the player's own choice whether the game sends performance summaries to the server (client
//! probe, concept 1b). Off by default; changed in the Huginn tab of the options (HGN_SettingsSubMenu) and saved with
//! the game's user settings.
//!
//! The game drops the module from its settings file whenever it loads the settings without Huginn, which it does in
//! the main menu after leaving a modded server ("Unknown keyword/data 'HGN_ClientSettings'", then the file is written
//! without it; test 7 December 2026). So the choice is also kept in Huginn's own file $profile:huginn_client.json
//! (the player's profile folder) and written back into the module when a world with Huginn loads (Restore), the way
//! CSI keeps its settings (COALITIONSquadInterface pak, Scripts/Game/Core/Enums & Containers/Json/CSI_SettingsJson.c).
//!
//! APIs: ModuleGameSettings with [Attribute] fields as in scripts/Game/Global/SCR_GameplaySettings.c:9-14; no
//! registration needed (CSI's CSI_GameSettings, COALITIONSquadInterface pak, Scripts/Game/Core/Enums &
//! Containers/CSI_Settings.c:10, is only declared); read with GetGame().GetGameUserSettings().GetModule(...) and
//! BaseContainer.Get as in scripts/Game/Global/Functions.c:23-28.
class HGN_ClientSettings : ModuleGameSettings
{
	static const string HGN_MODULE = "HGN_ClientSettings";
	static const string HGN_SEND = "m_bSendPerf";
	static const string HGN_FILE = "$profile:huginn_client.json";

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

	//------------------------------------------------------------------------------------------------
	//! Writes the choice from Huginn's own file back into the module, once per loaded world on a client. Without the
	//! file nothing changes (default off, or what the player set this session).
	//! APIs: FileIO.FileExists, JsonLoadContext.LoadFromFile/ReadValue as in HGN_Config; UserSettings.Set on the
	//! module as in CSI_SettingsJson.c:31-33.
	static void Restore()
	{
		if (!FileIO.FileExists(HGN_FILE))
			return;
		JsonLoadContext load = new JsonLoadContext();
		bool send;
		if (!load.LoadFromFile(HGN_FILE) || !load.ReadValue("sendPerf", send))
			return;
		UserSettings settings = GetGame().GetGameUserSettings().GetModule(HGN_MODULE);
		if (settings)
			settings.Set(HGN_SEND, send);
	}

	//------------------------------------------------------------------------------------------------
	//! Keeps the current choice in Huginn's own file; called by HGN_SettingsSubMenu after a change.
	//! APIs: JsonSaveContext.WriteValue/SaveToFile as in HGN_Config and CSI_SettingsJson.c:50-52.
	static void SaveFile()
	{
		JsonSaveContext save = new JsonSaveContext();
		save.WriteValue("sendPerf", IsSending());
		if (!save.SaveToFile(HGN_FILE))
			PrintFormat("HGN: cannot write %1, the Huginn setting lasts only until the game leaves the server", HGN_FILE,
				level: LogLevel.WARNING);
	}
}
