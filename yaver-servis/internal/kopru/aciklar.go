package kopru

import (
	"slices"
	"sync"
)

// Aciklar, her telefonun açık köprülerini sayar ve sınırını uygular.
type Aciklar struct {
	azami int

	kilit  sync.Mutex
	hatlar map[string][]*Hat // cihaz kimliğine göre, eskiden yeniye
}

func YeniAciklar(cihazBasinaAzami int) *Aciklar {
	return &Aciklar{azami: cihazBasinaAzami, hatlar: map[string][]*Hat{}}
}

// Ekle, telefonun sınırı aşılırsa en eski köprüsünü kapatır. Yenisi reddedilseydi, iOS'un
// öldürdüğü ama burada daha fark edilmemiş bağlantılar telefonu bir dakika dışarıda bırakırdı.
// Dönen işlev köprü bitince çağrılır.
func (a *Aciklar) Ekle(cihazID string, h *Hat) (cikar func()) {
	a.kilit.Lock()
	defer a.kilit.Unlock()
	acik := append(a.hatlar[cihazID], h)
	if len(acik) > a.azami {
		acik[0].Bitir(CokBaglanti)
		acik = slices.Delete(acik, 0, 1)
	}
	a.hatlar[cihazID] = acik
	return func() { a.cikar(cihazID, h) }
}

func (a *Aciklar) cikar(cihazID string, h *Hat) {
	a.kilit.Lock()
	defer a.kilit.Unlock()
	kalan := slices.DeleteFunc(a.hatlar[cihazID], func(x *Hat) bool { return x == h })
	if len(kalan) == 0 {
		delete(a.hatlar, cihazID)
		return
	}
	a.hatlar[cihazID] = kalan
}

// Sayi, telefonun sınıra sayılan köprüleridir.
func (a *Aciklar) Sayi(cihazID string) int {
	a.kilit.Lock()
	defer a.kilit.Unlock()
	return len(a.hatlar[cihazID])
}
