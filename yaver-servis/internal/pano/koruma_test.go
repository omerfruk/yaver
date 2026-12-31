package pano

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strconv"
	"strings"
	"testing"
)

// TestGercekPanoKoruma, paketteki bütün test dosyalarının gerçek macOS
// panosuna dokunmadığını ve Yeni çağrısının yalnızca izinli yardımcılarda
// (ile gercek_test.go'da) yapıldığını AST çözümlemesiyle doğrular.
func TestGercekPanoKoruma(t *testing.T) {
	t.Parallel()
	girdiler, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("paket dizini okunamadı: %v", err)
	}

	fset := token.NewFileSet()
	bulunan := make(map[string]bool)

	for _, girdi := range girdiler {
		ad := girdi.Name()
		if girdi.IsDir() || !strings.HasSuffix(ad, "_test.go") {
			continue
		}
		bulunan[ad] = true

		dosya, parseErr := parser.ParseFile(fset, ad, nil, parser.ParseComments)
		if parseErr != nil {
			t.Fatalf("%s ayrıştırılamadı: %v", ad, parseErr)
		}

		if ad == "gercek_test.go" {
			gercekTestDosyasiniDenetle(t, dosya)
			continue
		}

		testDosyasiniDenetle(t, fset, ad, dosya)
	}

	for _, gerekli := range []string{"ortak_test.go", "pano_test.go", "calistir_test.go", "koruma_test.go", "gercek_test.go"} {
		if !bulunan[gerekli] {
			t.Fatalf("beklenen test dosyası bulunamadı: %s", gerekli)
		}
	}
}

func gercekTestDosyasiniDenetle(t *testing.T, dosya *ast.File) {
	t.Helper()

	buildEtiketiVar := false
	for _, grup := range dosya.Comments {
		for _, yorum := range grup.List {
			if strings.TrimSpace(yorum.Text) == "//go:build gercek" {
				buildEtiketiVar = true
			}
		}
	}
	if !buildEtiketiVar {
		t.Fatalf("gercek_test.go dosyasında //go:build gercek etiketi zorunludur")
	}

	testSayisi := 0
	for _, bildirim := range dosya.Decls {
		fn, ok := bildirim.(*ast.FuncDecl)
		if !ok || fn.Recv != nil {
			continue
		}
		if strings.HasPrefix(fn.Name.Name, "Test") {
			testSayisi++
		}
	}
	if testSayisi != 1 {
		t.Fatalf("gercek_test.go yalnızca tek test içermelidir, bulunan: %d", testSayisi)
	}

	ast.Inspect(dosya, func(n ast.Node) bool {
		if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
			deger, err := strconv.Unquote(lit.Value)
			if err == nil && deger == "general" {
				t.Errorf("gercek_test.go genel panoyu kullanamaz")
			}
		}
		cagri, ok := n.(*ast.CallExpr)
		if !ok || !yeniCagrisiMi(cagri) {
			return true
		}
		fontVerildi := false
		for _, arg := range cagri.Args {
			icCagri, ok := arg.(*ast.CallExpr)
			if !ok {
				continue
			}
			if cagriAdi(icCagri.Fun) == "PanoAdi" && len(icCagri.Args) == 1 {
				if lit, ok := icCagri.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
					if deger, err := strconv.Unquote(lit.Value); err == nil && deger == "font" {
						fontVerildi = true
					}
				}
			}
		}
		if !fontVerildi {
			t.Errorf("gercek_test.go içindeki Yeni çağrısı PanoAdi(\"font\") vermelidir")
		}
		return true
	})
}

func testDosyasiniDenetle(t *testing.T, fset *token.FileSet, dosyaAdi string, dosya *ast.File) {
	t.Helper()

	yasakliAdlar := yasakliDizgiAdlariniTopla(dosya)
	yasakliAdlar["varsayilanKopyalaYolu"] = true
	yasakliAdlar["varsayilanYapistirYolu"] = true

	// Sahte çalıştırıcı yardımcısı yolları varsayılan bırakır; ona gerçek
	// çalıştırıcı verilirse test kullanıcının genel panosunu ezer.
	ast.Inspect(dosya, func(n ast.Node) bool {
		if kimlik, ok := n.(*ast.Ident); ok && kimlik.Name == "gercekCalistir" {
			t.Errorf("%s:%d: testler gerçek çalıştırıcıyı doğrudan kullanamaz", dosyaAdi, fset.Position(kimlik.Pos()).Line)
		}
		return true
	})

	var ortakIkiliYardimciGordu, ortakCalistiriciYardimciGordu bool

	for _, bildirim := range dosya.Decls {
		if gen, ok := bildirim.(*ast.GenDecl); ok {
			ast.Inspect(gen, func(n ast.Node) bool {
				switch dugum := n.(type) {
				case *ast.CallExpr:
					konum := fset.Position(dugum.Pos())
					if yeniCagrisiMi(dugum) {
						t.Errorf("%s:%d: paket düzeyinde Yeni() çağrılamaz", dosyaAdi, konum.Line)
					}
					if surecBaslatanCagriMi(dugum.Fun) {
						for _, arg := range dugum.Args {
							if ifadeYasakliAracIceriyorMu(arg, yasakliAdlar) {
								t.Errorf("%s:%d: gerçek pano aracı süreç başlatmaya verilemez (%s)",
									dosyaAdi, konum.Line, cagriAdi(dugum.Fun))
							}
						}
					}
				case *ast.CompositeLit:
					konum := fset.Position(dugum.Pos())
					if tipAdi(dugum.Type) == "Pano" {
						t.Errorf("%s:%d: paket düzeyinde doğrudan Pano yapısı kurulamaz", dosyaAdi, konum.Line)
					}
				}
				return true
			})
			continue
		}

		fn, ok := bildirim.(*ast.FuncDecl)
		if !ok {
			continue
		}
		fonkAdi := fn.Name.Name

		if dosyaAdi == "ortak_test.go" && fonkAdi == "sahteIkiliPano" {
			ortakIkiliYardimciGordu = true
			if !fonksiyonCagriIceriyorMu(fn.Body, "IkiliYollari") {
				t.Errorf("ortak_test.go: sahteIkiliPano her zaman IkiliYollari kullanmalıdır")
			}
		}
		if dosyaAdi == "ortak_test.go" && fonkAdi == "sahteCalistiriciPano" {
			ortakCalistiriciYardimciGordu = true
			if !fonksiyonCagriIceriyorMu(fn.Body, "CalistiriciIle") {
				t.Errorf("ortak_test.go: sahteCalistiriciPano her zaman CalistiriciIle kullanmalıdır")
			}
		}

		ast.Inspect(fn.Body, func(n ast.Node) bool {
			switch dugum := n.(type) {
			case *ast.CallExpr:
				konum := fset.Position(dugum.Pos())
				if yeniCagrisiMi(dugum) {
					izinli := dosyaAdi == "ortak_test.go" &&
						(fonkAdi == "sahteIkiliPano" || fonkAdi == "sahteCalistiriciPano")
					if !izinli {
						t.Errorf("%s:%d: Yeni() yalnızca ortak_test.go içindeki sahte yardımcılardan çağrılabilir (bulunan: %s)",
							dosyaAdi, konum.Line, fonkAdi)
					}
				}

				if surecBaslatanCagriMi(dugum.Fun) {
					for _, arg := range dugum.Args {
						if ifadeYasakliAracIceriyorMu(arg, yasakliAdlar) {
							t.Errorf("%s:%d: gerçek pano aracı süreç başlatmaya verilemez (%s)",
								dosyaAdi, konum.Line, cagriAdi(dugum.Fun))
						}
					}
				}

			case *ast.CompositeLit:
				konum := fset.Position(dugum.Pos())
				if tipAdi(dugum.Type) == "Pano" {
					t.Errorf("%s:%d: testlerde doğrudan Pano yapısı kurulamaz", dosyaAdi, konum.Line)
				}
				if tipAdi(dugum.Type) == "Komut" {
					for _, oge := range dugum.Elts {
						if kv, ok := oge.(*ast.KeyValueExpr); ok {
							if ifadeYasakliAracIceriyorMu(kv.Value, yasakliAdlar) {
								t.Errorf("%s:%d: Komut yapısına gerçek pano aracı verilemez", dosyaAdi, konum.Line)
							}
						} else if ifadeYasakliAracIceriyorMu(oge, yasakliAdlar) {
							t.Errorf("%s:%d: Komut yapısına gerçek pano aracı verilemez", dosyaAdi, konum.Line)
						}
					}
				}
			}
			return true
		})
	}

	if dosyaAdi == "ortak_test.go" {
		if !ortakIkiliYardimciGordu || !ortakCalistiriciYardimciGordu {
			t.Fatalf("ortak_test.go içinde sahteIkiliPano ve sahteCalistiriciPano bulunmalıdır")
		}
	}
}

func yasakliDizgiAdlariniTopla(dosya *ast.File) map[string]bool {
	sonuc := make(map[string]bool)
	ast.Inspect(dosya, func(n ast.Node) bool {
		switch d := n.(type) {
		case *ast.ValueSpec:
			for i, ad := range d.Names {
				if i < len(d.Values) && ifadeYasakliDizgiMi(d.Values[i]) {
					sonuc[ad.Name] = true
				}
			}
		case *ast.AssignStmt:
			for i, sol := range d.Lhs {
				ident, ok := sol.(*ast.Ident)
				if !ok || i >= len(d.Rhs) {
					continue
				}
				if ifadeYasakliDizgiMi(d.Rhs[i]) {
					sonuc[ident.Name] = true
				}
			}
		}
		return true
	})
	return sonuc
}

func ifadeYasakliDizgiMi(expr ast.Expr) bool {
	lit, ok := expr.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return false
	}
	deger, err := strconv.Unquote(lit.Value)
	if err != nil {
		return false
	}
	return yasakliAracDizgisiMi(deger)
}

func ifadeYasakliAracIceriyorMu(expr ast.Expr, yasakliAdlar map[string]bool) bool {
	bulundu := false
	ast.Inspect(expr, func(n ast.Node) bool {
		if bulundu {
			return false
		}
		switch d := n.(type) {
		case *ast.BasicLit:
			if d.Kind == token.STRING {
				if deger, err := strconv.Unquote(d.Value); err == nil && yasakliAracDizgisiMi(deger) {
					bulundu = true
					return false
				}
			}
		case *ast.Ident:
			if yasakliAdlar[d.Name] {
				bulundu = true
				return false
			}
		}
		return true
	})
	return bulundu
}

func yasakliAracDizgisiMi(s string) bool {
	return s == "/usr/bin/pbcopy" ||
		s == "/usr/bin/pbpaste" ||
		s == "pbcopy" ||
		s == "pbpaste" ||
		strings.Contains(s, "/usr/bin/pbcopy") ||
		strings.Contains(s, "/usr/bin/pbpaste")
}

func surecBaslatanCagriMi(fun ast.Expr) bool {
	switch cagriAdi(fun) {
	case "exec.Command",
		"exec.CommandContext",
		"os.StartProcess",
		"syscall.Exec",
		"syscall.ForkExec",
		"gercekCalistir",
		"IkiliYollari",
		"sahteIkiliPano":
		return true
	default:
		return false
	}
}

func yeniCagrisiMi(cagri *ast.CallExpr) bool {
	ad := cagriAdi(cagri.Fun)
	return ad == "Yeni" || strings.HasSuffix(ad, ".Yeni")
}

func fonksiyonCagriIceriyorMu(govde *ast.BlockStmt, aranan string) bool {
	bulundu := false
	ast.Inspect(govde, func(n ast.Node) bool {
		if bulundu {
			return false
		}
		if cagri, ok := n.(*ast.CallExpr); ok && cagriAdi(cagri.Fun) == aranan {
			bulundu = true
			return false
		}
		return true
	})
	return bulundu
}

func cagriAdi(fun ast.Expr) string {
	switch f := fun.(type) {
	case *ast.Ident:
		return f.Name
	case *ast.SelectorExpr:
		if x, ok := f.X.(*ast.Ident); ok {
			return x.Name + "." + f.Sel.Name
		}
		return f.Sel.Name
	default:
		return ""
	}
}

func tipAdi(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.SelectorExpr:
		return t.Sel.Name
	default:
		return ""
	}
}
