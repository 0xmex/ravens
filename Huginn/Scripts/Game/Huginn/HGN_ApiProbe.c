#ifdef HGN_TEST
//! Test only, temporary: answers open API questions on the dedicated server before HGN_ScriptMap and the config
//! are built. Removed again once the answers are in DESIGN.md.
//! - Does FileIO.FindFiles("$<AddonID>:scripts", ".c") list only that addon's files, and recursively?
//!   FileIO.FindFiles: "Find files with extension in given path on all FileSystems accessible for game" (API docs);
//!   callback (string fileName, FileAttribute attributes, string filesystem): scripts/Game/Helpers/SCR_FileIOHelper.c:529.
//! - Where does "$profile:" point, and can a pretty JSON file be written and read back there?
//!   PrettyJsonSaveContext: scripts/Game/generated/Plugins/Serialization/Presets/PrettyJsonSaveContext.c:13,
//!   SaveToFile: .../Presets/JsonSaveContext.c:16, LoadFromFile: .../Presets/JsonLoadContext.c:16.
class HGN_ApiProbe
{
	protected int m_iCount;
	protected int m_iDirs;
	protected int m_iPrinted;
	protected string m_sAddon;

	//------------------------------------------------------------------------------------------------
	void Run()
	{
		array<string> guids = {};
		GameProject.GetLoadedAddons(guids);
		foreach (string guid : guids)
		{
			string id = GameProject.GetAddonID(guid);
			m_sAddon = id;
			m_iCount = 0;
			m_iDirs = 0;
			m_iPrinted = 0;
			int start = System.GetTickCount();
			bool ok = FileIO.FindFiles(OnFile, "$" + id + ":scripts", ".c");
			PrintFormat("HGN probe find addon=%1 vanilla=%2 ok=%3 files=%4 dirs=%5 ms=%6", id,
				GameProject.IsVanillaAddon(guid), ok, m_iCount, m_iDirs, System.GetTickCount() - start, level: LogLevel.NORMAL);
		}

		array<string> paths = {"$Huginn:scripts/", "$Huginn:Scripts", "$Huginn:Scripts/", "$Huginn:", "$Huginn:scripts/Game/Huginn/", "scripts/", "Scripts/Game/Huginn/", "$ArmaReforger:scripts/Game/Global/", "$profile:", "$profile:../", "$DCOAI:scripts/"};
		array<string> exts = {".c", "c", ""};
		foreach (string p : paths)
		{
			foreach (string x : exts)
			{
				m_sAddon = p + " ext=" + x;
				m_iCount = 0;
				m_iDirs = 0;
				m_iPrinted = 2;
				bool okv = FileIO.FindFiles(OnFile, p, x);
				PrintFormat("HGN probe var path=%1 ext=%2 ok=%3 files=%4 dirs=%5", p, x, okv, m_iCount, m_iDirs, level: LogLevel.NORMAL);
			}
		}

		m_sAddon = "(all)";
		m_iCount = 0;
		m_iDirs = 0;
		m_iPrinted = 0;
		bool okAll = FileIO.FindFiles(OnFile, "scripts/Game/Huginn", ".c");
		PrintFormat("HGN probe find path=scripts/Game/Huginn ok=%1 files=%2", okAll, m_iCount, level: LogLevel.NORMAL);

		PrintFormat("HGN probe profile exists=%1 dir=%2", FileIO.FileExists("$profile:"),
			FileIO.FileExists("$profile:logs"), level: LogLevel.NORMAL);

		PrettyJsonSaveContext up = new PrettyJsonSaveContext();
		up.WriteValue("probe", 1);
		PrintFormat("HGN probe up saved=%1 exists=%2 file=%3", up.SaveToFile("$profile:../hgn-up.json"),
			FileIO.FileExists("$profile:../hgn-up.json"), FileIO.FileExists("$Huginn:scripts/Game/Huginn/HGN_ApiProbe.c"),
			level: LogLevel.NORMAL);

		JsonLoadContext upLoad = new JsonLoadContext();
		int upVal;
		bool upLoaded = upLoad.LoadFromFile("$profile:../hgn-up.json");
		PrintFormat("HGN probe uploaded loaded=%1 read=%2 value=%3", upLoaded, upLoad.ReadValue("probe", upVal), upVal,
			level: LogLevel.NORMAL);

		// FileIO.OpenFile: scripts/Game/Helpers/SCR_FileIOHelper.c:236; existence of a file above $profile:
		FileHandle hExisting = FileIO.OpenFile("$profile:../hgn-up.json", FileMode.READ);
		FileHandle hMissing = FileIO.OpenFile("$profile:../hgn-missing.json", FileMode.READ);
		FileHandle hBroken = FileIO.OpenFile("$profile:../hgn-broken.json", FileMode.WRITE);
		if (hBroken)
		{
			hBroken.WriteLine("{ \"census\": tru");
			hBroken.Close();
		}
		JsonLoadContext brokenLoad = new JsonLoadContext();
		PrintFormat("HGN probe open existing=%1 missing=%2 brokenWritten=%3 brokenLoads=%4", hExisting != null,
			hMissing != null, hBroken != null, brokenLoad.LoadFromFile("$profile:../hgn-broken.json"), level: LogLevel.NORMAL);
		if (hExisting)
			hExisting.Close();

		PrettyJsonSaveContext save = new PrettyJsonSaveContext();
		save.WriteValue("_help", "probe");
		save.WriteValue("census", true);
		save.WriteValue("censusMinutes", 5);
		bool saved = save.SaveToFile("$profile:hgn-probe.json");

		JsonLoadContext load = new JsonLoadContext();
		bool loaded = load.LoadFromFile("$profile:hgn-probe.json");
		bool census;
		int minutes;
		bool r1 = load.ReadValue("census", census);
		bool r2 = load.ReadValue("censusMinutes", minutes);
		bool r3 = load.ReadValue("missing", minutes);
		PrintFormat("HGN probe json saved=%1 loaded=%2 census=%3/%4 minutes=%5/%6 missing=%7", saved, loaded, r1, census,
			r2, minutes, r3, level: LogLevel.NORMAL);
	}

	//------------------------------------------------------------------------------------------------
	protected void OnFile(string fileName, FileAttribute attributes = 0, string filesystem = string.Empty)
	{
		if (attributes & FileAttribute.DIRECTORY)
			m_iDirs++;
		else
			m_iCount++;

		if (m_iPrinted < 4)
		{
			m_iPrinted++;
			PrintFormat("HGN probe file addon=%1 name=%2 attr=%3 fs=%4", m_sAddon, fileName, attributes, filesystem,
				level: LogLevel.NORMAL);
		}
	}
}
#endif
