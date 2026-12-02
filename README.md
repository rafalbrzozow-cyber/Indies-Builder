# Przerabiacz paczek na pliki .indies

Program bierze paczki piosenek (te, które użytkownik sam ściągnął) i zamienia je na gotowe pliki
`.indies`, które gra czyta od razu — bez ręcznego klikania i bez dodatkowych programów.

## Jak używać (najprościej)

1. Pobierz `IndiesBuilder.exe` (z zakładki *Releases*).
2. Wrzuć program do jednego folderu z paczkami.
3. Uruchom go dwukrotnym kliknięciem.
4. Program sam tworzy obok siebie dwa foldery:
   - `DO_ZROBIENIA` — tutaj wkładasz paczki (pliki `.rb3con`, `.zip` albo rozpakowane foldery),
   - `GOTOWE` — tutaj pojawiają się gotowe pliki `.indies`.
5. Uruchom program ponownie po wrzuceniu paczek. Pliki `.indies` przenieś do gry.

Można też przeciągnąć paczkę (albo kilka paczek) na ikonę programu — wtedy gotowy plik
zapisze się w tym samym folderze, w którym leży paczka.

## Co program robi w środku

- wyciąga z paczki dźwięk i nuty,
- składa ścieżki (perkusja, bas, gitary, wokal) w jeden utwór stereo i pilnuje, żeby nie trzeszczał,
- zamienia nuty na cztery poziomy trudności,
- dodaje sekcje utworu (zwrotka, refren itd.),
- robi okładkę: jeśli paczka jej nie ma, pobiera ją z internetu, a gdy się nie uda — rysuje własną,
- dokłada krótką zapowiedź utworu,
- pakuje wszystko w jeden plik `.indies`.

Jeden utwór to zwykle 2–3 sekundy pracy.

## Czego program nie zrobi

- Nie pobiera paczek — zakupione/ściągnięte paczki wkłada użytkownik.
- Nie przerobi paczek z zabezpieczonym dźwiękiem (program wypisze wtedy czytelną informację).
  Potrzebna jest wersja paczki z normalnym dźwiękiem.

## Budowanie ze źródeł (dla ciekawskich)

Potrzebne: Go 1.22+, kompilator C (MinGW/MSYS2, np. `gcc`) oraz biblioteki libogg i libvorbis.

```
# w folderze projektu
powershell -ExecutionPolicy Bypass -File build_win.ps1
```

Skrypt sam pobierze i zbuduje biblioteki dźwiękowe do folderu `_libs`, a potem zbuduje
`IndiesBuilder.exe`.

Ręcznie:

```
export CGO_ENABLED=1 CC=gcc
go build -o IndiesBuilder.exe .
```
