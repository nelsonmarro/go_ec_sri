package ride

import (
	"strings"
	"testing"

	"github.com/johnfercher/maroto/v2/pkg/consts/fontstyle"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMetricsWidthDependsOnTheGlyphs(t *testing.T) {
	m := newMetrics()
	wide := m.width("WWWWWWWWWW", fontstyle.Normal, 7)
	narrow := m.width("iiiiiiiiii", fontstyle.Normal, 7)
	assert.Greater(t, wide, 2*narrow, "ten W are more than twice as wide as ten i")
	assert.Greater(t, m.width("nnnnnnnnnn", fontstyle.Bold, 7), m.width("nnnnnnnnnn", fontstyle.Normal, 7), "bold is wider")
	assert.Greater(t, m.width("WWWWWWWWWW", fontstyle.Normal, 14), 1.9*wide, "the size scales the width")
	assert.Zero(t, m.width("", fontstyle.Normal, 7))
}

func TestMetricsWrap(t *testing.T) {
	m := newMetrics()
	t.Run("wide capitals need more lines than narrow letters", func(t *testing.T) {
		w := m.wrap(strings.Repeat("W", 40), 30, fontstyle.Normal, 7)
		i := m.wrap(strings.Repeat("i", 40), 30, fontstyle.Normal, 7)
		assert.Greater(t, len(w), 1)
		assert.Equal(t, strings.Repeat("W", 40), strings.Join(w, ""))
		assert.Less(t, len(i), len(w))
		assert.Equal(t, strings.Repeat("i", 40), strings.Join(i, ""))
	})
	t.Run("a word longer than the line is split without losing characters", func(t *testing.T) {
		long := strings.Repeat("abcdefghij", 20)
		lines := m.wrap(long, 30, fontstyle.Normal, 7)
		assert.Greater(t, len(lines), 1)
		assert.Equal(t, long, strings.Join(lines, ""))
		for _, l := range lines {
			assert.LessOrEqual(t, m.width(l, fontstyle.Normal, 7), 30.0, l)
		}
	})
	t.Run("words wrap at spaces", func(t *testing.T) {
		assert.Equal(t, []string{"uno dos", "tres"}, m.wrap("uno dos tres", m.width("uno dos", fontstyle.Normal, 7)+0.1, fontstyle.Normal, 7))
	})
	t.Run("a split word leaves its tail open for the next word", func(t *testing.T) {
		lines := m.wrap("x "+strings.Repeat("W", 40)+" fin", 30, fontstyle.Normal, 7)
		assert.Equal(t, "x", lines[0])
		assert.Equal(t, "x"+strings.Repeat("W", 40)+" fin", strings.Join(lines, ""))
		for _, l := range lines {
			assert.LessOrEqual(t, m.width(l, fontstyle.Normal, 7), 30.0, l)
		}
	})
	t.Run("empty string is one empty line", func(t *testing.T) {
		assert.Equal(t, []string{""}, m.wrap("", 30, fontstyle.Normal, 7))
	})
	t.Run("accents and eñe are measured", func(t *testing.T) {
		s := "COMPAÑÍA DE TRANSPORTE Y LOGÍSTICA áéíóú"
		require.NotPanics(t, func() { m.wrap(s, 40, fontstyle.Bold, 8) })
		assert.Equal(t, strings.ReplaceAll(s, " ", ""), strings.ReplaceAll(strings.Join(m.wrap(s, 40, fontstyle.Bold, 8), ""), " ", ""))
	})
	t.Run("a width narrower than one glyph still advances", func(t *testing.T) {
		assert.Equal(t, "WWW", strings.Join(m.wrap("WWW", 0.5, fontstyle.Normal, 7), ""))
	})
}

func TestColumnWidth(t *testing.T) {
	// 190 mm of page between margins, a twelfth each; minus the text margins and 1 mm.
	assert.InDelta(t, 190.0/12*6-2-1, colWidth(6, 2, 0), 0.0001)
	assert.InDelta(t, 190.0-1, colWidth(12, 0, 0), 0.0001)
}
