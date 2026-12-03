# Historia zmian

## 1.3 — grudzień 2026

- Naprawione utwory, które w grze zawieszały się albo nie chciały się wczytać —
  dotyczyło to m.in. „Don't Go In The Forest” i „The Dirt I'm Buried In”.
  Program uzupełnia teraz wszystko, czego gra wymaga, nawet gdy paczka miała
  tylko jedną trudność:
  - wszystkie cztery poziomy trudności są zawsze wypełnione (łatwy, normalny,
    trudny, ekstremalny),
  - mapa tempa kończy się kilkanaście uderzeń za ostatnią nutą, na pełnych
    uderzeniach — wcześniej kończyła się w połowie ułamka i gra gubiła rytm
    albo stawała w miejscu,
  - każda piosenka dostaje fazy (wstęp, refren, zakończenie), bez których gra
    nie ma czego pokazać w świetle i potrafi się zablokować,
  - dźwięk jest zawsze wskazany w opisie utworu, więc gra nie szuka go po omacku,
  - okładka jest zawsze kwadratowym obrazkiem 500×500 w formacie PNG — wcześniej
    zdjęcie z paczki trafiało tam jako JPEG i grała zawieszała wczytywanie,
  - zapowiedź utworu ma dokładnie 12 sekund, jest mono i w standardowej jakości.
- Nuty są wyrównywane do siatki szesnastki, bez duplikatów, najwyżej dwie
  jednocześnie i bez lawiny hi-hatu — czyli tak, jak da się zagrać na bębnach.
- Trudniejsze i łatwiejsze poziomy powstają automatycznie z najbardziej
  szczegółowego poziomu, jeśli paczka miała tylko jeden.
- Poprawione poziomy „łatwy” w paczkach, które dotąd go nie miały.

## 1.2 — grudzień 2026

- Obsługa plików `.sng` (nowy format paczek z Clone Hero, YARG i Rock Band 3) —
  także wtedy, gdy leżą w środku ZIP-a.
- Opis utworu czytany także z pliku `song.yml` (paczki YARG), gdy nie ma `song.ini`.
- Archiwum z całą płytą (kilka utworów w podfolderach albo kilka plików `.sng`)
  daje teraz tyle gotowych plików, ile jest utworów — zamiast jednego losowego.
- Dwie piosenki o tej samej nazwie nie nadpisują już siebie nawzajem.
- Śmieci systemowe z Maca (`__MACOSX`, pliki z kropką) nie psują rozpoznawania utworu.
- Paczki z Rock Band 3 (także te z zaszyfrowanym dźwiękiem) są teraz odczytywane
  i zamieniane na gotowe utwory — wcześniej program je pomijał.
- Paczki z PlayStation 3 (pliki `.edat`) mają jasną wskazówkę, skąd wziąć wersję,
  która zadziała.

## 1.1 — grudzień 2026

- Nowy wygląd w barwach Smash Drums: ciemne tło, złote akcenty, kolorowe plakietki
  i plakat w karcie kolejki.
- Pełne polskie nazwy przycisków, statusów i komunikatów.
- Pasek postępu z licznikiem „3 z 10 utworów” i wyraźny przycisk **Zatrzymaj**.
- Czwarta statystyka na karcie kolejki: ile paczek czeka w kolejce.
- Zakładka **Biblioteka**: kafelki z okładkami, wyszukiwanie i odtwarzacz zapowiedzi.
- Zakładka **Ustawienia**: foldery, okładki z internetu, zapowiedź utworu, jakość dźwięku.
- Paczki z zabezpieczonym dźwiękiem są pomijane z czytelnym wyjaśnieniem zamiast błędu.
- Program zapamiętuje gotowe utwory, więc ponowne uruchomienie nie przetwarza ich od nowa.
- Zapamiętuje też paczki z zabezpieczonym dźwiękiem i pokazuje je od razu jako pominięte.
- Jedno okno programu: drugie kliknięcie w ikonę przywołuje otwarte okno, a upuszczone
  pliki trafiają do tej samej listy.

## 1.0 — listopad 2026

- Pierwsza wersja: zamiana paczek (folder, ZIP, RAR, 7z, paczki z konsoli) na pliki `.indies`.
- Cztery poziomy trudności, podział na części utworu, okładka i zapowiedź.
- Wersja okienkowa i wersja dla skryptów (`IndiesBuilder-cli.exe`).
