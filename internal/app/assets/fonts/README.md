# Offline typefaces

Both native apps register these static faces at startup. The regular build uses the checked-in TrueType files and needs no font downloads.

| Face | Input archive | Changes | License |
| --- | --- | --- | --- |
| Geist 400, 600 | [@fontsource/geist 5.3.1](https://registry.npmjs.org/@fontsource/geist/-/geist-5.3.1.tgz) | Latin WOFF decoded to TTF, plus Latin Ext, Vietnamese and Cyrillic at weight 400 | [SIL OFL 1.1](OFL-Geist.txt) |
| Geist Mono 400 | [@fontsource/geist-mono 5.3.1](https://registry.npmjs.org/@fontsource/geist-mono/-/geist-mono-5.3.1.tgz) | Latin WOFF decoded to TTF | [SIL OFL 1.1](OFL-GeistMono.txt) |
| Woody Sans SC 400, 500 | [@ibm/plex-sans-sc 1.1.0](https://registry.npmjs.org/@ibm/plex-sans-sc/-/plex-sans-sc-1.1.0.tgz) | IBM Plex Sans SC subset, renamed to respect the reserved name Plex | [SIL OFL 1.1](OFL-SC.txt) |
| Woody Sans TC 400 | [@ibm/plex-sans-tc 1.1.1](https://registry.npmjs.org/@ibm/plex-sans-tc/-/plex-sans-tc-1.1.1.tgz) | Renamed supplemental subset | [SIL OFL 1.1](OFL-SC.txt) |
| Woody Sans JP 400 | [@ibm/plex-sans-jp 3.0.0](https://registry.npmjs.org/@ibm/plex-sans-jp/-/plex-sans-jp-3.0.0.tgz) | Renamed supplemental subset | [SIL OFL 1.1](OFL-SC.txt) |
| Woody Sans KR 400 | [@ibm/plex-sans-kr 1.1.0](https://registry.npmjs.org/@ibm/plex-sans-kr/-/plex-sans-kr-1.1.0.tgz) | Renamed supplemental subset | [SIL OFL 1.1](OFL-SC.txt) |
| Woody Sans Arabic 400 | [@ibm/plex-sans-arabic 1.1.0](https://registry.npmjs.org/@ibm/plex-sans-arabic/-/plex-sans-arabic-1.1.0.tgz) | Renamed supplemental subset | [SIL OFL 1.1](OFL-SC.txt) |

The IBM archives contain the same license text. The additional subsets cover catalog characters missing from earlier faces. Arabic retains shaping tables.

The Chinese subset requests GB 2312, CJK punctuation, fullwidth ASCII and non-ASCII characters found in the Go sources. Unavailable glyphs fall back to installed fonts. Code uses Geist Mono for Latin and Woody Sans SC for Chinese comments.

To regenerate, save each archive above as `<package>.tgz` in one directory, omitting the npm scope and version (for example `plex-sans-kr.tgz`). With Python 3 and `fonttools==4.61.1`, run `python3 internal/app/assets/fonts/rebuild.py /path/to/archives`. The script verifies SHA-256 before reading each archive.
