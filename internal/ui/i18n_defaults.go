package kodoui

import "github.com/OpenKodo/kodo/internal/config"

// displayThreadTitle keeps the internal "New Session" sentinel intact while
// showing the localized title in Turkish.
func (a *App) displayThreadTitle(title string) string {
	if title == "New Session" {
		return a.tl("New Session", "Yeni Oturum")
	}
	return title
}

// agentProfileDisplay localizes the built-in default sub-agent profiles when
// Turkish is active; user-created profiles are shown verbatim.
func (a *App) agentProfileDisplay(prof config.AgentProfile) (name, role, prompt string) {
	if !a.isTR() {
		return prof.Name, prof.Role, prof.SystemPrompt
	}
	switch prof.ID {
	case "architect":
		return "Sistem Mimarı", "Mimari ve Modül Sınırları", "Temiz modül sınırlarına, minimum yüzey alanına, veri değişmezlerine ve geriye dönük uyumsuz kırılmaların olmamasına odaklan."
	case "debugger":
		return "Kök Neden Hata Ayıklayıcı", "Yeniden Üret, İzole Et ve Regresyon Testi", "Önce hatayı bir komutla yeniden üret, tam olarak başarısız olan değişmezi izle, minimal cerrahi düzeltme uygula ve çıkış kodunun 0 olduğunu doğrula."
	case "reviewer":
		return "Kod ve Güvenlik İnceleyicisi", "Güvenlik, Eşzamanlılık ve Uç Durum Denetimi", "Farkları yarış koşulları, nil başvuruları, enjeksiyon vektörleri, kaynak sızıntıları ve eksik hata kontrolleri açısından titizlikle denetle."
	case "explorer":
		return "Hızlı Kod Tabanı Kaşifi", "Paralel Salt Okunur Arama ve Sentez", "grep_search ve read_file ile sembolleri, çağıranları ve dosya yapılarını hızla bul; kısa ve olgusal bir özet döndür."
	}
	return prof.Name, prof.Role, prof.SystemPrompt
}

// promptTemplateDisplay localizes the built-in default slash prompt templates
// in Turkish; custom templates are shown verbatim.
func (a *App) promptTemplateDisplay(pr config.PromptTemplate) (desc, content string) {
	if !a.isTR() {
		return pr.Description, pr.Content
	}
	switch pr.ID {
	case "review":
		return "Sahnelenmemiş git değişikliklerinin derin mimari, güvenlik ve eşzamanlılık incelemesi",
			"Bu çalışma alanındaki tüm mevcut git değişikliklerini incele. Somut hataları, yarış koşullarını, uç durumları veya mimari gerilemeleri önem derecesine göre kesin dosya ve satır referanslarıyla sırala."
	case "commit-plan":
		return "Derleme/testleri doğrula ve atomik geleneksel commit'ler hazırla",
			"Projenin derlemesini ve birim testlerini çalıştır, mevcut farkı özetle ve temiz atomik commit mesajları öner."
	case "perf-audit":
		return "Temel performansı ölç, sıcak yol darboğazlarını gider ve farkı raporla",
			"Gerçek bir kıyaslamayla güncel sıcak yol gecikmesini/tahsislerini ölç, darboğazı optimize et ve öncesi/sonrası farkını kanıtlamak için kıyaslamayı yeniden çalıştır."
	}
	return pr.Description, pr.Content
}
