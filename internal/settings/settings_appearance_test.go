package settings

import "testing"

func TestAStoredShapeKeepsItsShape(t *testing.T) {
	for _, shape := range []string{ShapeRound, ShapeSoft, ShapeSquare, ShapeLeaf} {
		if got := loadFrom(t, `{"shape":"`+shape+`"}`).Shape; got != shape {
			t.Errorf("a stored %q loads as %q", shape, got)
		}
	}
}

func TestAnInstallWithNoStoredShapeStartsOnSoft(t *testing.T) {
	if got := loadFrom(t, `{}`).Shape; got != ShapeSoft {
		t.Errorf("a settings.json without a shape loads as %q, want soft", got)
	}
	s, err := Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Get().Shape; got != ShapeSoft {
		t.Errorf("an install with no settings.json draws %q, want soft", got)
	}
}

func TestAThemeTheWebInterfaceOffersIsKept(t *testing.T) {
	for _, theme := range []string{ThemeSystem, ThemeDark, ThemeLight} {
		if got := loadFrom(t, `{"theme":"`+theme+`"}`).Theme; got != theme {
			t.Errorf("a stored %q loads as %q", theme, got)
		}
	}
}

func TestAnUnknownThemeLoadsAsNoChoice(t *testing.T) {
	for _, doc := range []string{`{}`, `{"theme":"sepia"}`} {
		if got := loadFrom(t, doc).Theme; got != "" {
			t.Errorf("%s loads the theme as %q, want none", doc, got)
		}
	}
}

func TestAShapeNoPickerOffersFallsBackToSoft(t *testing.T) {
	for _, doc := range []string{`{"shape":"oval"}`, `{"shape":""}`} {
		if got := loadFrom(t, doc).Shape; got != ShapeSoft {
			t.Errorf("%s loads as %q, want soft", doc, got)
		}
	}
}

func TestAStoredLightGlyphStyleAndLayoutAreKept(t *testing.T) {
	for _, light := range []string{LightOff, LightEdge, LightGlow, LightStone} {
		if got := loadFrom(t, `{"light":"`+light+`"}`).Light; got != light {
			t.Errorf("a stored light %q loads as %q", light, got)
		}
	}
	for _, glyphs := range []string{GlyphsFilled, GlyphsLine} {
		if got := loadFrom(t, `{"glyphs":"`+glyphs+`"}`).Glyphs; got != glyphs {
			t.Errorf("stored glyphs %q load as %q", glyphs, got)
		}
	}
	for _, layout := range []string{LayoutCards, LayoutFlat} {
		if got := loadFrom(t, `{"layout":"`+layout+`"}`).Layout; got != layout {
			t.Errorf("a stored layout %q loads as %q", layout, got)
		}
	}
}

func TestAnUnknownOrMissingLookFallsBackToGlimStonesDefaults(t *testing.T) {
	for _, doc := range []string{`{}`, `{"light":"","glyphs":"","layout":""}`, `{"light":"neon","glyphs":"outline","layout":"grid"}`} {
		s := loadFrom(t, doc)
		if s.Light != LightEdge || s.Glyphs != GlyphsFilled || s.Layout != LayoutCards {
			t.Errorf("%s loads as light %q, glyphs %q, layout %q, want edge, filled, cards", doc, s.Light, s.Glyphs, s.Layout)
		}
	}
}

func TestSpeedsAreCountedInBytesUnlessBitsAreStored(t *testing.T) {
	for doc, want := range map[string]string{
		`{}`:                       SpeedBytes,
		`{"speedUnit":"bytes"}`:    SpeedBytes,
		`{"speedUnit":"bits"}`:     SpeedBits,
		`{"speedUnit":"furlongs"}`: SpeedBytes,
	} {
		if got := loadFrom(t, doc).SpeedUnit; got != want {
			t.Errorf("%s loads as %q, want %q", doc, got, want)
		}
	}
}

func TestAStoredGroundToneAndStrengthAreKept(t *testing.T) {
	s := loadFrom(t, `{"tone":"#3DDBD9","toneStrength":"strong"}`)
	if s.Tone != "#3DDBD9" || s.ToneStrength != ToneStrong {
		t.Errorf("loads as tone %q, strength %q, want #3DDBD9, strong", s.Tone, s.ToneStrength)
	}
	for _, strength := range []string{ToneNeutral, ToneSoft, ToneStrong} {
		if got := loadFrom(t, `{"toneStrength":"`+strength+`"}`).ToneStrength; got != strength {
			t.Errorf("a stored strength %q loads as %q", strength, got)
		}
	}
}

func TestAGroundToneThatIsNoColourFollowsTheAccentAtSoft(t *testing.T) {
	for _, doc := range []string{`{}`, `{"tone":"","toneStrength":""}`, `{"tone":"red;}","toneStrength":"loud"}`} {
		s := loadFrom(t, doc)
		if s.Tone != "" || s.ToneStrength != ToneSoft {
			t.Errorf("%s loads as tone %q, strength %q, want none, soft", doc, s.Tone, s.ToneStrength)
		}
	}
}
