package app

import "testing"

func TestPNGCompressionLevelConfig(t *testing.T) {
	newTestSite(t, nil)
	for option, expected := range map[string]pngCompressionLevel{
		"": DefaultCompression,
		"pngCompressionLevel: DefaultCompression": DefaultCompression,
		"pngCompressionLevel: NoCompression":      NoCompression,
		"pngCompressionLevel: BestSpeed":          BestSpeed,
		"pngCompressionLevel: BestCompression":    BestCompression,
		"pngCompressionLevel: defaultcompression": DefaultCompression,
		"pngCompressionLevel: bestcompression":    BestCompression,
		"pngCompressionLevel: Fast":               DefaultCompression,
	} {
		writeTestFile(t, configFileName, "theme: x\n"+option+"\n")
		for _, source := range []string{"written by the user", "written by mbgen"} {
			config := readConfig()
			if config.pngCompressionLevel != expected {
				t.Errorf("%q, %s: expected %s, got %s", option, source, expected, config.pngCompressionLevel)
			}
			writeConfig(config)
		}
	}
}
