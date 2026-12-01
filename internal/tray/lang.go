package tray

// Menu and message texts. Turkish is the default language.
type texts struct {
	Enabled, Restart                     string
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
		Enabled: "Etkin", Restart: "Yeniden başlat",
		Preset: "Ön ayar", Auto: "Otomatik (en iyisini bul)", AutoBusy: "Otomatik: deneniyor…", Methods: "Yöntemler",
		Custom: "Özel", DNS: "DNS", Off: "Kapalı",
		Scope: "Kapsam", ScopeAll: "Tüm siteler", ScopeList: "Yalnızca liste", EditList: "Listeyi düzenle…",
		CheckUpdate: "Güncellemeleri denetle", InstallUpdate: "%s sürümünü kur", Updating: "Güncelleniyor…",
		AutoUpdate: "Otomatik güncelle", About: "Hakkında", Exit: "Çıkış",
		TipOn: "Yescord: açık", TipOff: "Yescord: kapalı",
		TuneOK:            "En iyi yöntem bulundu: %s",
		TuneNoBlock:       "Bu bağlantıda engel görünmüyor. Ayarlar değişmedi.",
		TuneFailed:        "Çalışan bir yöntem bulunamadı. Ayarlar değişmedi.",
		UpToDate:          "Yescord güncel.",
		UpdateCheckFailed: "Güncellemeler denetlenemedi.",
		UpdateFailed:      "Güncelleme kurulamadı.",
	},
	"en": {
		Enabled: "Enabled", Restart: "Restart",
		Preset: "Preset", Auto: "Auto (find the best)", AutoBusy: "Auto: testing…", Methods: "Methods",
		Custom: "Custom", DNS: "DNS", Off: "Off",
		Scope: "Scope", ScopeAll: "All sites", ScopeList: "List only", EditList: "Edit list…",
		CheckUpdate: "Check for updates", InstallUpdate: "Install %s", Updating: "Updating…",
		AutoUpdate: "Update automatically", About: "About", Exit: "Exit",
		TipOn: "Yescord: on", TipOff: "Yescord: off",
		TuneOK:            "Best method found: %s",
		TuneNoBlock:       "Nothing looks blocked on this connection. Settings unchanged.",
		TuneFailed:        "No working method found. Settings unchanged.",
		UpToDate:          "Yescord is up to date.",
		UpdateCheckFailed: "Could not check for updates.",
		UpdateFailed:      "The update could not be installed.",
	},
}

const (
	langMenuTitle = "Dil / Language"
	aboutText     = "Yescord %s\n\nfrom afroximity, with love <3\n\nGoodbyeDPI 0.2.3rc3 (ValdikSS) · WinDivert 2.2.2 (basil00)"
)
