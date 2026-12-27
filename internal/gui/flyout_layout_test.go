package gui

import (
	L "github.com/YuanZhe-99/Nextcloud-MyGo/locales"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
	"testing"
)

// TestFlyoutActionsFit checks the full button bounds, including translated text and focus padding.
func TestFlyoutActionsFit(t *testing.T) {
	defer i18n.SetLocaleFunc(nil)
	for _, lang := range []string{"en", "zh-Hans", "zh-Hant", "ja"} {
		t.Run(lang, func(t *testing.T) {
			i18n.SetLocaleFunc(func() string { return lang })
			a, _ := testApp(t, true)
			tt := ui.NewTester(a.flyoutView, 380, 560)
			defer tt.Close()
			tt.SetLocale(lang)
			for _, w := range []float32{380, 376, 348, 340, 320} {
				tt.Resize(w, 560)
				for _, action := range []string{L.ActionPause(), L.ActionResume()} {
					tt.Frame()
					tt.Frame()
					for i, name := range []string{L.TrayOpen(), action, L.ActionCheckNow(), L.TrayQuitStop()} {
						r, ok := tt.Find(name)
						if !ok || r.X < 8 || r.X+r.W > w-8 || r.Y+r.H > 560 {
							t.Errorf("action %d at %g: %+v", i, w, r)
						}
					}
					if err := tt.Click(action); err != nil {
						t.Fatal(err)
					}
				}
			}
		})
	}
}
