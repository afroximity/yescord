package tray

// Menu and message texts. Turkish is the default language.
type texts struct {
	Enabled, Restart                     string
	DNSEnabled, Startup                  string
	SettingFailed                        string
	Preset, Auto, AutoBusy, Methods      string
	Custom, DNS, Off                     string
	Scope, ScopeAll, ScopeList, EditList string
	CheckUpdate, InstallUpdate, Updating string
	AutoUpdate, About, Exit              string
	TipOn, TipOff                        string
	TuneOK, TuneNoBlock, TuneFailed      string
	UpToDate, UpdateCheckFailed          string
	UpdateFailed                         string
}

var langs = map[string]texts{
	"tr": {
		SettingFailed: "Ayar değiştirilemedi.", Enabled: "DPI Bypass", Restart: "Yeniden başlat",
		DNSEnabled: "DNS şifreleme", Startup: "Başlangıçta başlat",
		Preset: "Hazır profil", Auto: "Otomatik (en iyisini bul)", AutoBusy: "Otomatik: deneniyor…", Methods: "Elle yöntem",
		Custom: "Özel", DNS: "DNS sağlayıcısı", Off: "Kapalı (önceki DNS ayarları)",
		Scope: "Kapsam", ScopeAll: "Tüm siteler", ScopeList: "Yalnızca liste", EditList: "Listeyi düzenle…",
		CheckUpdate: "Güncellemeleri denetle", InstallUpdate: "%s sürümünü kur", Updating: "Güncelleniyor…",
		AutoUpdate: "Otomatik güncelle", About: "Hakkında", Exit: "Çıkış",
		TipOn: "%s: açık", TipOff: "%s: kapalı",
		TuneOK:            "En iyi yöntem bulundu: %s",
		TuneNoBlock:       "Bu bağlantıda engel görünmüyor. Ayarlar değişmedi.",
		TuneFailed:        "Çalışan bir yöntem bulunamadı. Ayarlar değişmedi.",
		UpToDate:          "%s güncel.",
		UpdateCheckFailed: "Güncellemeler denetlenemedi.",
		UpdateFailed:      "Güncelleme kurulamadı.",
	},
	"en": {
		SettingFailed: "Could not change the setting.", Enabled: "DPI Bypass", Restart: "Restart",
		DNSEnabled: "DNS Encryption", Startup: "Start with Windows",
		Preset: "Starting profile", Auto: "Auto (find the best)", AutoBusy: "Auto: testing…", Methods: "Manual method",
		Custom: "Custom", DNS: "DNS provider", Off: "Off (previous DNS settings)",
		Scope: "Scope", ScopeAll: "All sites", ScopeList: "List only", EditList: "Edit list…",
		CheckUpdate: "Check for updates", InstallUpdate: "Install %s", Updating: "Updating…",
		AutoUpdate: "Update automatically", About: "About", Exit: "Exit",
		TipOn: "%s: on", TipOff: "%s: off",
		TuneOK:            "Best method found: %s",
		TuneNoBlock:       "Nothing looks blocked on this connection. Settings unchanged.",
		TuneFailed:        "No working method found. Settings unchanged.",
		UpToDate:          "%s is up to date.",
		UpdateCheckFailed: "Could not check for updates.",
		UpdateFailed:      "The update could not be installed.",
	},
}

const (
	langMenuTitle = "Dil / Language"
	aboutText     = "%s %s\n\nfrom afroximity, with love <3\n\nGoodbyeDPI 0.2.3rc3 (ValdikSS) · WinDivert 2.2.2 (basil00) · dnscrypt-proxy 2.1.21 (DNSCrypt)"
)
