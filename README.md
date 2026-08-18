# VIF Transfer Watcher

Aplicatie Windows scrisa in Go care foloseste un singur set comun de rapoarte
VIF pentru a genera doua tipuri de PDF final:

- `RAPTRAS2` + raport(oarte) `STVACTAA`/`VITA3`: raport continuu Trasabilitate + pret;
- `MVTRMUL1` + `RAPTRAS2` + catalogul comun de pret: raport Transfer + trasabilitate + pret.

Fisierele sunt recunoscute dupa codul raportului din continut, nu dupa numele
PDF-ului.

## Foldere

Programul foloseste trei foldere de intrare si unul comun de iesire:

| Folder | Cod acceptat |
|---|---|
| `fisiere transfer intrare` | `MVTRMUL1` |
| `fisiere trasabilitate intrare` | `RAPTRAS2` |
| `fisiere pret intrare` | unul sau mai multe `STVACTAA`/`VITA3` |
| `rapoarte finale` | ambele tipuri de raport final |

`processed` pastreaza toate sursele rularilor complete, `errors` este disponibil
pentru operare, iar `logs` contine jurnalul zilnic. Un fisier pus in folderul
gresit ramane pe loc si este raportat clar in log.

## Flux automat

1. Programul asteapta un `RAPTRAS2`, cel putin un raport de pret si cel putin
   un `MVTRMUL1`. Data finala din transfer stabileste data ambelor rapoarte.
2. Preturile sunt combinate intr-un catalog exact pe LOT, iar fiecare transfer
   este corelat cu aceeasi trasabilitate si acelasi catalog de pret.
3. Rapoartele `TR1_2` si `TR1_3` sunt generate separat in `rapoarte finale`.
4. Sursele sunt mutate in `processed` numai dupa ce raportul de pret si toate
   tipurile din `required_transfer_types` au fost finalizate.
5. La orice eroare, sursele raman in foldere pentru corectare sau reincercare.

Starea persistenta din `processed\.vif-state` impiedica dublarea rapoartelor,
verifica iesirile prin SHA-256 si reia automat o arhivare intrerupta.

## Raport Trasabilitate + pret

Raportul contine un singur tabel continuu, fara impartire dupa zilele din
trasabilitate. Intra numai LOT-urile transferurilor active care sunt comune
intre `RAPTRAS2` si catalogul de pret, iar pretul este asociat prin match exact
`LOT` -> `LOT`. Data abatorizarii unui LOT poate fi anterioara datei
transferului.

Data tinta este data finala citita din `MVTRMUL1`. Daca sunt prezente ambele
transferuri, ele trebuie sa indice aceeasi data; altfel intregul set este oprit
fara iesiri partiale. `Data stocului` din STVACTAA si datele din VITA3 descriu
catalogul sursa, dar nu mai stabilesc data raportului final. La final se
calculeaza:

- greutatea medie = Kg total / numar carcase;
- pretul mediu ponderat = valoare totala / Kg total.

Pretul zero este o valoare valida si nu este tratat ca pret lipsa.

## Raport Transfer + trasabilitate + pret

Toate liniile din `MVTRMUL1` raman in raport. Pentru fiecare LOT se cauta
independent datele din `RAPTRAS2` si pretul din catalog. Pentru transfer, match-ul
este strict LOT-la-LOT si nu filtreaza dupa data de introducere a pretului:

- lipsa trasabilitatii este marcata `LIPSA TRASA`;
- lipsa pretului este marcata `FARA PRET`, cu `-` in coloanele de pret;
- un pret zero ramane afisat ca `0,00`.

Raportul are sumar initial, detalii delimitate clar pe zile de transfer, total
la finalul fiecarei zile si rezumat general. Nu genereaza subtotal pe LOT
SAMCOM. Formulele sunt:

- vaci / 4 = numar total de linii / 4;
- greutate medie = Kg total / (Buc total / 4);
- pret mediu ponderat = valoare / Kg care au pret.

## Utilizare

Procesare continua in consola:

```powershell
.\vif_watcher.exe run
```

O singura scanare:

```powershell
.\vif_watcher.exe once
```

Procesare manuala a unui transfer, fara mutarea surselor:

```powershell
.\vif_watcher.exe process `
  --transfer "transfer.pdf" `
  --trasabilitate "trasabilitate.pdf" `
  --pret "pret-partea-1.pdf;pret-partea-2.pdf" `
  --output "rapoarte finale"
```

Procesare manuala numai pentru Trasabilitate + pret:

```powershell
.\vif_watcher.exe process-prices `
  --transfer "transfer.pdf" `
  --trasabilitate "trasabilitate.pdf" `
  --pret "pret.pdf" `
  --output "rapoarte finale"
```

Instalare ca serviciu, din PowerShell deschis ca Administrator si pozitionat in
folderul aplicatiei:

```powershell
cd "C:\cale\catre\VIFTransferWatcher_1.6.4_windows_amd64"
.\vif_watcher.exe install
.\vif_watcher.exe start
```

Oprire si dezinstalare:

```powershell
.\vif_watcher.exe stop
.\vif_watcher.exe uninstall
```

## Configurare

Caile relative din `config.json` sunt rezolvate fata de folderul configuratiei.

| Camp | Rol |
|---|---|
| `input_folder` | Intrare `MVTRMUL1` |
| `trace_input_folder` | Intrare `RAPTRAS2` |
| `price_input_folder` | Intrare comuna `STVACTAA`/`VITA3` |
| `output_folder` | Ambele rapoarte finale |
| `processed_folder` | Toate sursele arhivate si starea persistenta |
| `error_folder` | Folder operational pentru erori |
| `log_folder` | Loguri zilnice |
| `poll_interval_sec` | Intervalul dintre scanari |
| `file_stable_sec` | Perioada minima fara modificarea PDF-ului |
| `max_pdf_size_mb` | Limita unui PDF |
| `pdf_parse_timeout_sec` | Timeout pentru extragerea PDF |
| `cleanup_previous_run` | Camp pastrat pentru compatibilitate; arhivele nu se sterg automat |
| `required_transfer_types` | Tipurile necesare inainte de arhivarea setului |

## Dezvoltare

Necesita Go 1.24 sau mai nou.

```powershell
go test ./...
go vet ./...
.\scripts\package.ps1
```

Detaliile despre recuperare sunt in `ROBUSTETE_SI_OPERARE.md`.
