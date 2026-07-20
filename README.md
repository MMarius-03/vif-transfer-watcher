# VIF Transfer Watcher

Aplicatie Windows scrisa in Go care coreleaza rapoarte VIF de transfer cu rapoarte
de trasabilitate si genereaza PDF-uri cu numarul de abatorizare.

Aplicatia poate rula interactiv, o singura data sau ca Windows Service. Programarea
orei de executie nu face parte momentan din proiect.

## Fluxul zilnic

Exemplu:

1. Prima rulare primeste transferul din ziua 3 si trasabilitatea pentru zilele
   1-2-3.
2. Raportul rezultat este validat, iar cele doua surse sunt mutate din
   `fisiere de intrare` in `processed`.
3. Urmatoarea rulare primeste transferul din ziua 4 si trasabilitatea 2-3-4.
4. Numai dupa generarea reusita a noului raport, PDF-urile sursa ale rularii
   precedente sunt sterse din `processed`.
5. Sursele zilei 4 sunt mutate in `processed` si devin backup-ul curent.

Astfel, folderul de intrare nu amesteca doua rulari, iar programul pastreaza o
singura rulare de rezerva. Starea anti-duplicat din `processed\.vif-state` nu este
stearsa. Daca noua rulare esueaza, backup-ul precedent si fisierele noi raman
neatinse.

Comportamentul poate fi dezactivat cu:

```json
"cleanup_previous_run": false
```

## Utilizare

Procesare continua in consola:

```powershell
.\vif_watcher.exe run
```

O singura scanare a folderului configurat:

```powershell
.\vif_watcher.exe once
```

Instalare ca serviciu, dintr-un terminal deschis ca Administrator:

```powershell
.\vif_watcher.exe install
.\vif_watcher.exe start
```

Oprire si dezinstalare:

```powershell
.\vif_watcher.exe stop
.\vif_watcher.exe uninstall
```

Aplicatia creeaza automat folderele configurate la prima pornire.

## Configurare

Configuratia implicita este in `config.json`. Caile relative sunt rezolvate fata
de folderul in care se afla configuratia.

| Camp | Rol |
|---|---|
| `input_folder` | PDF-uri noi |
| `output_folder` | Rapoarte generate |
| `processed_folder` | Sursele ultimei rulari si starea anti-duplicat |
| `error_folder` | PDF-uri invalide |
| `log_folder` | Loguri zilnice |
| `poll_interval_sec` | Intervalul dintre scanari |
| `file_stable_sec` | Perioada minima fara modificari |
| `transfer_wait_minutes` | Asteptarea trasabilitatii |
| `max_pdf_size_mb` | Limita unui PDF |
| `pdf_parse_timeout_sec` | Timeout pentru extragerea textului |
| `cleanup_previous_run` | Pastreaza numai sursele ultimei rulari reusite |

## Dezvoltare

Necesita Go 1.24 sau mai nou.

```powershell
go test ./...
go vet ./...
.\scripts\package.ps1
```

Testele de integrare cu documente VIF reale sunt omise automat atunci cand
fixture-urile locale, excluse din repository, nu sunt disponibile.

Detaliile despre recuperare si scenariile de avarie sunt in
`ROBUSTETE_SI_OPERARE.md`.
