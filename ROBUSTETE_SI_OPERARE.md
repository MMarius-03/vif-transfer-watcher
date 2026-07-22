# VIF Watcher - robustete si operare

## Rulare recomandata

Pentru productie, programul trebuie instalat ca Windows Service. Inchiderea unei
ferestre, `Alt+F4` sau delogarea utilizatorului nu opresc serviciul.

```powershell
.\vif_watcher.exe install
.\vif_watcher.exe start
```

Pentru diagnostic interactiv:

```powershell
.\vif_watcher.exe once -no-move -ignore-stability
.\vif_watcher.exe run
```

## Garantii importante

- O singura instanta poate procesa acelasi folder de intrare.
- In modul serviciu, un PDF trebuie observat nemodificat cel putin perioada
  `file_stable_sec` si trebuie sa contina semnatura `%PDF-` si marcajul `%%EOF`.
- Fisierul este verificat din nou dupa parsare; daca s-a modificat intre timp,
  procesarea se amana fara mutarea lui.
- Numarul de linii extras trebuie sa coincida cu numarul declarat de raportul VIF,
  atunci cand acesta este disponibil.
- Raportul final este scris temporar, redeschis si verificat, apoi publicat atomic.
- O amprenta SHA-256 si un bon persistent din `processed\.vif-state` impiedica
  regenerarea aceluiasi transfer dupa o cadere sau o copiere duplicata.
- Trasabilitatea comuna ramane in intrare pana cand sunt finalizate toate
  tipurile din `required_transfer_types` (implicit `TR1_2` si `TR1_3`).
- Dupa o rulare noua reusita, sursele rularii precedente sunt sterse din
  `processed`, iar sursele noi devin singurul backup curent.
- O eroare de disc, permisiuni sau folder output indisponibil nu muta intrarile;
  acestea raman pentru reincercare.

## Scenarii acoperite

| Scenariu | Comportament |
|---|---|
| PDF in curs de copiere | Asteapta pana cand dimensiunea si data nu se mai schimba |
| Copie cu data veche pastrata | Observarea in doua cicluri impiedica procesarea prematura |
| Data fisierului este in viitor | Nu ramane blocat definitiv din cauza ceasului |
| PDF gol, trunchiat sau fara `%%EOF` | Mutat in `errors`, cu motiv in log |
| PDF prea mare | Refuzat conform `max_pdf_size_mb` |
| PDF parolat, scanat fara text sau corupt intern | Refuzat si mutat in `errors` |
| Extragerea PDF se blocheaza | Oprita dupa `pdf_parse_timeout_sec` |
| Fisierul se schimba in timpul parsarii | Lasat in intrare si reincercat |
| Format VIF schimbat si sunt extrase prea putine linii | Raportul este refuzat |
| Totaluri interne inconsistente | Raportul este refuzat |
| LOT cu doua numere de abatorizare diferite | Corelarea este oprita ca ambigua |
| LOT lipsa in trasabilitate | Raport generat cu `LIPSA` si warning |
| Transfer fara trasabilitate | Asteapta limita configurata, apoi merge in `errors` |
| Trasabilitate fara transfer | Ramane disponibila pentru un transfer ulterior |
| `SC1->SC2` si `SC1->SC3` sosesc in rulari separate | Primul transfer este arhivat, iar trasabilitatea ramane pentru al doilea |
| Cadere dupa al doilea transfer, inainte de mutarea trasabilitatii | La repornire, starea persistenta finalizeaza arhivarea |
| Doua servicii sau serviciu plus rulare manuala | A doua procesare omite ciclul |
| Acelasi PDF este copiat din nou | Raportul valid existent este reutilizat |
| Rulare ziua 3, apoi rulare ziua 4 | Sursele zilei 3 sunt sterse numai dupa validarea raportului zilei 4 |
| Cadere inainte de generare | La repornire se reia iesirea rezervata |
| Cadere in timpul scrierii PDF | Fisierul temporar nu devine raport final |
| Cadere dupa PDF, inainte de mutarea intrarii | Bonul persistent previne duplicarea |
| `Alt+F4` in mod interactiv | Iesirea ramane fie absenta, fie completa; intrarea poate fi reluata |
| Lipsa spatiu pe disc | Generarea esueaza, intrarile raman in loc |
| Output fara permisiuni | Generarea esueaza, intrarile raman in loc |
| Raport cu acelasi nume deja existent | Este ales un nume unic; nu se suprascrie |
| Antivirusul blocheaza temporar redenumirea | Publicarea este reincercata scurt |
| Foldere pe volume diferite | Mutarea foloseste copiere verificata si stergerea sursei |
| Coliziune de nume in `processed` sau `errors` | Este generat un nume unic |
| Camp scris gresit in `config.json` | Pornirea esueaza explicit, fara valori ignorate tacit |
| Doua destinatii configurate identic | Configuratia este refuzata |
| `config.json` salvat de Notepad cu UTF-8 BOM | Este acceptat |
| Panica neasteptata intr-un ciclu | Este logata; serviciul continua la ciclul urmator |

## Recuperare

1. Verifica ultimul fisier din `logs`.
2. Pentru o problema de continut, corecteaza sau reexporta PDF-ul din `errors` si
   pune copia corecta inapoi in `fisiere de intrare`.
3. Pentru o problema de disc, retea sau permisiuni, remediaza infrastructura;
   fisierele ramase in intrare vor fi reincercate automat.
4. Nu sterge manual `processed\.vif-state` decat daca doresti intentionat
   reprocesarea unor duplicate deja finalizate.

PDF-urile imagine fara strat de text si PDF-urile protejate cu parola nu sunt
convertite prin OCR; ele sunt tratate ca intrari invalide.
