//! Huginn's settings from $profile:huginn.json (on the dedicated server <-profile>/profile/huginn.json, next to the
//! settings of other mods). Huginn writes the file with every switch on and the default numbers when it is missing,
//! adds keys a newer version brings, and never overwrites a file it cannot read (the admin's edit stays, Huginn
//! warns and runs with the defaults). Decided with Ben on 6 December 2026.
//!
//! APIs (checked on the test server, 6 December 2026: written, read back, missing keys read as false):
//! - FileIO.FileExists: scripts/Game/Helpers/SCR_FileIOHelper.c:20
//! - PrettyJsonSaveContext: scripts/Game/generated/Plugins/Serialization/Presets/PrettyJsonSaveContext.c:13,
//!   SaveToFile: .../Presets/JsonSaveContext.c:16, WriteValue: scripts/Game/generated/Plugins/Serialization/SaveContext.c:21
//! - JsonLoadContext.LoadFromFile: .../Presets/JsonLoadContext.c:16, ReadValue: .../Serialization/LoadContext.c:21
//! The profile root above it ($profile:../) can be written and read but FileExists and OpenFile fail there, so a
//! missing file could not be told from a broken one; therefore the file lives in $profile:.
class HGN_Config
{
	static const string HGN_PATH = "$profile:huginn.json";
	protected static const string HGN_HELP = "https://github.com/ravens-arma/ravens/blob/main/docs/ADMIN.md#huginnjson";

	bool m_bHitches = true;
	bool m_bCensus = true;
	bool m_bEvents = true;
	bool m_bEventMods = true;
	bool m_bClients = true;
	bool m_bNet = true;
	int m_iCensusMinutes = 5;
	//! The server's name for the server line, set by the admin: the dedicated server has no script API for its own
	//! name (ServerInfo.GetName() stays empty there, live server 8 December 2026). Empty: Huginn tries ServerInfo.
	string m_sServerName;

	//! "created", "read", "completed" (keys added), "broken" (not readable, defaults used), "unwritable"
	string m_sFile;

	//------------------------------------------------------------------------------------------------
	void Load()
	{
		if (!FileIO.FileExists(HGN_PATH))
		{
			m_sFile = "created";
			if (!Save())
				m_sFile = "unwritable";
			return;
		}

		JsonLoadContext load = new JsonLoadContext();
		if (!load.LoadFromFile(HGN_PATH))
		{
			m_sFile = "broken";
			PrintFormat("HGN: %1 cannot be read (a typo?), running with the defaults; fix it or delete it to get a fresh one",
				HGN_PATH, level: LogLevel.WARNING);
			return;
		}

		int missing;
		if (!load.ReadValue("hitches", m_bHitches))
		{
			m_bHitches = true;
			missing++;
		}
		if (!load.ReadValue("census", m_bCensus))
		{
			m_bCensus = true;
			missing++;
		}
		if (!load.ReadValue("events", m_bEvents))
		{
			m_bEvents = true;
			missing++;
		}
		if (!load.ReadValue("eventMods", m_bEventMods))
		{
			m_bEventMods = true;
			missing++;
		}
		if (!load.ReadValue("clients", m_bClients))
		{
			m_bClients = true;
			missing++;
		}
		if (!load.ReadValue("net", m_bNet))
		{
			m_bNet = true;
			missing++;
		}
		if (!load.ReadValue("serverName", m_sServerName))
		{
			m_sServerName = "";
			missing++;
		}
		if (!load.ReadValue("censusMinutes", m_iCensusMinutes) || m_iCensusMinutes < 0)
		{
			m_iCensusMinutes = 5;
			missing++;
		}

		m_sFile = "read";
		if (missing > 0)
		{
			// a newer Huginn brought keys (or a value was invalid): write the admin's values plus the defaults
			m_sFile = "completed";
			if (!Save())
				m_sFile = "unwritable";
		}
	}

	//------------------------------------------------------------------------------------------------
	protected bool Save()
	{
		PrettyJsonSaveContext save = new PrettyJsonSaveContext();
		save.WriteValue("_help", HGN_HELP);
		save.WriteValue("serverName", m_sServerName);
		save.WriteValue("hitches", m_bHitches);
		save.WriteValue("census", m_bCensus);
		save.WriteValue("censusMinutes", m_iCensusMinutes);
		save.WriteValue("events", m_bEvents);
		save.WriteValue("eventMods", m_bEventMods);
		save.WriteValue("clients", m_bClients);
		save.WriteValue("net", m_bNet);
		bool ok = save.SaveToFile(HGN_PATH);
		if (!ok)
			PrintFormat("HGN: cannot write %1, running with the defaults", HGN_PATH, level: LogLevel.WARNING);
		return ok;
	}

	//------------------------------------------------------------------------------------------------
	//! The settings in effect, for the config line.
	string Fields()
	{
		return string.Format("file=%1 hitches=%2 census=%3 censusMinutes=%4 events=%5 eventMods=%6 clients=%7 net=%8",
			m_sFile, Bit(m_bHitches), Bit(m_bCensus), m_iCensusMinutes, Bit(m_bEvents), Bit(m_bEventMods), Bit(m_bClients),
			Bit(m_bNet));
	}

	//------------------------------------------------------------------------------------------------
	protected static int Bit(bool b)
	{
		if (b)
			return 1;
		return 0;
	}
}
