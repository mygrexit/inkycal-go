# Embedded fonts

| File | Origin | Licence |
|---|---|---|
| `NotoSans-SemiCondensed.ttf`, `NotoSans-SemiCondensedMedium.ttf` | Google Noto, taken over from Inkycal | SIL OFL 1.1 ([text](LICENSE_OFL.txt)) |
| `NotoSans-SemiCondensedBold.ttf`, `NotoSerifDisplay-SemiBold.ttf` | Google Noto (notofonts/latin-greek-cyrillic, hinted) | SIL OFL 1.1 |
| `NotoSerif-*.ttf`, `NotoSansMono-*.ttf` | Google Noto (notofonts.github.io, hinted), reduced as below | SIL OFL 1.1 |
| `NotoEmoji.ttf` | Google Noto Emoji, monochrome (google/fonts `ofl/notoemoji`) | SIL OFL 1.1 |
| `weathericons-regular-webfont.ttf` | Weather Icons by Erik Flowers, taken over from Inkycal | SIL OFL 1.1 |
| `MaterialIcons.ttf` | Google Material Icons, taken over from Inkycal | Apache 2.0 ([text](LICENSE_APACHE-2.0.txt)) |

Noto Serif and Noto Sans Mono hold Latin, Greek, Cyrillic, punctuation, currencies and arrows only:

```bash
pyftsubset <font>.ttf --layout-features='*' --unicodes=U+0020-007E,U+00A0-024F,U+0370-03FF,U+0400-04FF,U+2000-206F,U+20A0-20CF,U+2190-21FF,U+2212,U+2022,U+2026
```

`../testdata/ascii.ttf` is the ASCII part of `NotoSans-SemiCondensed.ttf`, for the test that replaces missing characters.
