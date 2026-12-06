//! Huginn (Ravens): the Huginn tab in the options. Binds the checkbox widget "SendPerf" of
//! UI/layouts/Menus/SettingsMenu/HGN_SettingsSubMenu.layout to HGN_ClientSettings.m_bSendPerf; the base class saves the
//! settings when the tab is left.
//!
//! APIs (data007):
//! - SCR_SettingsSubMenuBase, OnTabCreate, m_aSettingsBindings, LoadSettings, save in OnTabHide:
//!   scripts/Game/UI/Menu/SettingsMenu/SCR_SettingsSubMenuBase.c:1-46
//! - SCR_SettingBindingGameplay(module, field, widget name) and LoadSettings in OnTabCreate:
//!   scripts/Game/UI/Menu/SettingsMenu/SCR_AudioSettingsSubMenu.c:8-19 (SCR_GameplaySettingsSubMenu.c:41-98 alike)
//! - the binding finds a SCR_CheckboxComponent under the widget name inside "ScrollLayout0":
//!   scripts/Game/UI/Menu/SettingsMenu/SCR_SettingsBindingBase.c:28-37, 57-90, 135-147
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
}
