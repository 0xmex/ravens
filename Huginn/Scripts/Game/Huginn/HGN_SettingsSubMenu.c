//! Huginn (Ravens): the Huginn tab in the options. Binds the No/Yes spin box "SendPerf" of
//! UI/layouts/Menus/SettingsMenu/HGN_SettingsSubMenu.layout to HGN_ClientSettings.m_bSendPerf; the base class saves the
//! settings when the tab is left.
//!
//! APIs (data007):
//! - SCR_SettingsSubMenuBase, OnTabCreate, m_aSettingsBindings, LoadSettings, save in OnTabHide:
//!   scripts/Game/UI/Menu/SettingsMenu/SCR_SettingsSubMenuBase.c:1-46
//! - SCR_SettingBindingGameplay(module, field, widget name) and LoadSettings in OnTabCreate:
//!   scripts/Game/UI/Menu/SettingsMenu/SCR_AudioSettingsSubMenu.c:8-19 (SCR_GameplaySettingsSubMenu.c:41-98 alike)
//! - the binding finds the SCR_SpinBoxComponent under the widget name inside "ScrollLayout0" and stores the item
//!   index (0 No, 1 Yes) in the bool: scripts/Game/UI/Menu/SettingsMenu/SCR_SettingsBindingBase.c:28-37, 57-115,
//!   196-219; vanilla shows its bool settings the same way (UI/layouts/Menus/SettingsMenu/GameplaySettings.layout:264-279,
//!   WLib_SpinBox with "#AR-UI_No" "#AR-UI_Yes", data010)
//! - a mod's tab is a SCR_TabViewContent in an override of SettingsSuperMenu.layout, as ACE does
//!   (ACECoreDev pak, UI/layouts/Menus/SettingsMenu/SettingsSuperMenu.layout:18-24)
class HGN_SettingsSubMenu : SCR_SettingsSubMenuBase
{
	//------------------------------------------------------------------------------------------------
	override void OnTabCreate(Widget menuRoot, ResourceName buttonsLayout, int index)
	{
		super.OnTabCreate(menuRoot, buttonsLayout, index);

		m_aSettingsBindings.Clear();
		m_aSettingsBindings.Insert(new SCR_SettingBindingGameplay(HGN_ClientSettings.HGN_MODULE, HGN_ClientSettings.HGN_SEND,
			"SendPerf"));
		LoadSettings();
	}

	//------------------------------------------------------------------------------------------------
	//! Also keeps the choice in Huginn's own file (HGN_ClientSettings: the game drops the module outside Huginn).
	override protected void OnMenuItemChanged(SCR_SettingsBindingBase binding)
	{
		super.OnMenuItemChanged(binding);
		HGN_ClientSettings.SaveFile();
	}

	//------------------------------------------------------------------------------------------------
	override void OnTabHide()
	{
		super.OnTabHide();
		HGN_ClientSettings.SaveFile();
	}
}
