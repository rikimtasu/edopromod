package theme

import (
	_ "embed"
	"sync"

	"github.com/egoist/mygo/ui"
)

// UIFontFamily is the embedded Google Font family used across the entire EDOProMod UI.
const UIFontFamily = "Chakra Petch"

//go:embed fonts/ChakraPetch-Regular.ttf
var chakraPetchRegular []byte

//go:embed fonts/ChakraPetch-Medium.ttf
var chakraPetchMedium []byte

//go:embed fonts/ChakraPetch-SemiBold.ttf
var chakraPetchSemiBold []byte

//go:embed fonts/ChakraPetch-Bold.ttf
var chakraPetchBold []byte

var registerFontsOnce sync.Once

// RegisterFonts registers the embedded Google Font family with mygo's text engine.
func RegisterFonts() {
	registerFontsOnce.Do(func() {
		for _, data := range [][]byte{
			chakraPetchRegular,
			chakraPetchMedium,
			chakraPetchSemiBold,
			chakraPetchBold,
		} {
			if len(data) > 0 {
				_ = ui.RegisterFont(data, UIFontFamily)
			}
		}
	})
}
