# Embedded text faces

Both clients load these static TrueType faces without a network request. The interface and chat use Inter at its 14 pt optical setting, Noto Sans SC for Chinese, and supplemental Korean and Arabic glyphs. Code uses JetBrains Mono with the same CJK fallback. Operating-system fonts supply any remaining glyphs in user content.

| Face | Original source | Local input | License |
| --- | --- | --- | --- |
| Inter 4.001, 400 / 500 / 600 | [Inter variable](https://github.com/google/fonts/tree/main/ofl/inter) | `inter.ttf` and `inter.txt` | [OFL](OFL-inter.txt) |
| Woody Noto SC 400 / 500 | [Noto Sans SC 2.004 variable](https://github.com/google/fonts/tree/main/ofl/notosanssc) | `noto-sc.ttf` and `noto-sc.txt` | [OFL](OFL-noto-sc.txt) |
| JetBrains Mono 2.211, 400 | [JetBrains Mono variable](https://github.com/google/fonts/tree/main/ofl/jetbrainsmono) | `jetbrains-mono.ttf` and `jetbrains-mono.txt` | [OFL](OFL-jetbrains-mono.txt) |
| Woody Sans KR 400 | [@ibm/plex-sans-kr 1.1.0](https://registry.npmjs.org/@ibm/plex-sans-kr/-/plex-sans-kr-1.1.0.tgz) | `plex-sans-kr.tgz` | [OFL](OFL-Plex.txt) |
| Woody Sans Arabic 400 | [@ibm/plex-sans-arabic 1.1.0](https://registry.npmjs.org/@ibm/plex-sans-arabic/-/plex-sans-arabic-1.1.0.tgz) | `plex-sans-arabic.tgz` | [OFL](OFL-Plex.txt) |

The variable faces are converted to static weights. The Chinese subset requests GB 2312, CJK punctuation, fullwidth ASCII and additional characters from the Go sources and UI catalogs. The Noto and IBM subsets are renamed. Both IBM archives contain the same license. The Arabic subset retains the shaping tables.

To rebuild, save the upright TTF and its adjacent `OFL.txt` from each Google Fonts directory under the local names above, alongside the two IBM tarballs. Use Python 3 and `fonttools==4.61.1`. Run `python3 internal/app/assets/fonts/rebuild.py /path/to/inputs`. The script checks every SHA-256 digest before use and rejects missing UI glyphs. The build and tests use the checked-in TTFs.
