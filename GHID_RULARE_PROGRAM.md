# Ghid de rulare - VIF Transfer Watcher 1.6.5

Acest ghid descrie instalarea, rularea zilnica si verificarea programului
`VIFTransferWatcher_1.6.5_windows_amd64`.

## 1. Rolul programului

Programul citeste rapoarte PDF exportate din VIF si genereaza automat:

1. `Trasabilitate+Pret DD.MM.YYYY.pdf`;
2. `Transfer 1_2 detaliat DD.MM.YYYY.pdf`;
3. `Transfer 1_3 detaliat DD.MM.YYYY.pdf`.

Corelarea se face strict dupa LOT. Numele PDF-ului sursa nu stabileste data sau
tipul raportului; programul citeste codul si datele din continutul PDF-ului.

Raportul Trasabilitate + pret este independent si citeste numai `RAPTRAS2` si
raportul/rapoartele de pret. Raportul Transfer + trasabilitate + pret foloseste
suplimentar `MVTRMUL1`; cele doua fluxuri nu se conditioneaza reciproc.

## 2. Folderul programului

Folderul recomandat este:

```text
C:\Users\Marius\Desktop\VIFTransferWatcher_1.6.5_windows_amd64
```

Structura folosita:

| Folder | Continut |
|---|---|
| `fisiere transfer intrare` | Rapoarte `MVTRMUL1`, tipurile `TR1_2` si `TR1_3` |
| `fisiere trasabilitate intrare` | Un singur raport general `RAPTRAS2` |
| `fisiere pret intrare` | Un raport general sau mai multe rapoarte `VITA3`/`STVACTAA` |
| `rapoarte finale` | Cele trei PDF-uri rezultate |
| `processed` | Sursele arhivate dupa o rulare completa |
| `logs` | Jurnalul programului |
| `errors` | Folder operational pentru erori |

Nu redenumiti si nu stergeti folderele programului. Caile pot fi schimbate din
`config.json`, dar fiecare rol trebuie sa indice un folder diferit.

## 3. Regula intervalelor

Transferul unei zile poate contine LOT-uri abatorizate sau introduse in zile
anterioare. Din acest motiv, rapoartele de trasabilitate si pret trebuie
generate pe un interval general, nu doar pentru ziua transferului.

Exemplu verificat pentru transferul din 05.08.2026:

- trasabilitate generala: 31.07.2026 - 05.08.2026;
- pret general: incepand cu 31.07.2026 si incluzand ziua 05.08.2026;
- transferuri: 05.08.2026.

Reguli obligatorii:

- In `fisiere trasabilitate intrare` se pune exact un singur `RAPTRAS2` general.
- Nu se pune raportul zilnic impreuna cu raportul general de trasabilitate.
- Raportul general trebuie sa inceapa cel tarziu la data celui mai vechi LOT
  prezent in transfer.
- Pentru pret se poate folosi un singur raport general sau mai multe rapoarte
  care, impreuna, acopera toate LOT-urile.
- Daca acelasi LOT are doua preturi diferite, programul opreste procesarea si
  raporteaza conflictul in log.

Pentru operare simpla, folositi acelasi interval larg pentru trasabilitate si
pret: de la cea mai veche zi necesara pana la ziua raportului curent.

## 4. Instalarea ca serviciu Windows

Deschideti Windows PowerShell cu `Run as Administrator`, apoi executati:

```powershell
cd "C:\Users\Marius\Desktop\VIFTransferWatcher_1.6.5_windows_amd64"
.\vif_watcher.exe version
.\vif_watcher.exe install
.\vif_watcher.exe start
```

Comanda `version` trebuie sa afiseze:

```text
1.6.5
```

Verificarea serviciului:

```powershell
Get-Service VIFTransferWatcher
```

Starea normala este `Running`.

Important: comanda `.\vif_watcher.exe` cauta executabilul in folderul curent.
Daca PowerShell este in `C:\Windows\System32`, comanda nu va functiona. Folositi
mai intai `cd` catre folderul programului sau calea completa a executabilului.

## 5. Actualizarea de la o versiune veche

Opriti si dezinstalati serviciul vechi:

```powershell
cd "C:\cale\catre\versiunea-veche"
.\vif_watcher.exe stop
.\vif_watcher.exe uninstall
```

Instalati apoi versiunea noua:

```powershell
cd "C:\Users\Marius\Desktop\VIFTransferWatcher_1.6.5_windows_amd64"
.\vif_watcher.exe install
.\vif_watcher.exe start
```

Nu instalati doua versiuni simultan. Serviciul Windows foloseste un singur nume:
`VIFTransferWatcher`.

## 6. Rularea zilnica

1. Generati raportul general de trasabilitate pentru intervalul necesar.
2. Generati raportul general de pret pentru intervalul necesar.
3. Copiati un singur `RAPTRAS2` in `fisiere trasabilitate intrare`.
4. Copiati raportul sau rapoartele de pret in `fisiere pret intrare`.
5. Copiati transferurile `TR1_2` si `TR1_3` in `fisiere transfer intrare`.
6. Asteptati procesarea si verificati `rapoarte finale`.

Ordinea copierii nu este critica. Programul asteapta pana cand are sursele
necesare. Este recomandat sa copiati PDF-urile numai dupa ce exportul VIF s-a
terminat complet.

Raportul Trasabilitate + pret foloseste trasabilitatea si raportul/rapoartele de
pret. Ziua raportului este cea mai recenta data reala de sacrificare din
trasabilitate, indiferent de data miscarii din transfer. Transferurile isi
folosesc separat data proprie si fac asocierea cu trasabilitatea si pretul
strict prin LOT.

Daca `TR1_2` si `TR1_3` indica date finale diferite, programul nu genereaza
nimic si scrie eroarea in log. Nu combinati transferuri din zile diferite in
acelasi set activ.

Dupa o rulare completa:

- cele trei rapoarte raman in `rapoarte finale`;
- toate sursele sunt copiate, verificate si mutate in `processed`;
- folderele de intrare devin goale.

La o eroare, sursele raman pe loc pentru corectare sau reincercare.

## 7. Verificarea rapoartelor finale

Pe prima pagina a fiecarui raport de transfer verificati:

- `Trasa OK` trebuie sa fie egal cu `Linii`;
- `Lipsa trasa` trebuie sa fie `0`;
- `Pret OK` trebuie sa fie egal cu `Linii`;
- `Fara pret` trebuie sa fie `0`.

Formula folosita in raportul de transfer este:

```text
Vaci / 4 = numar total de linii / 4
```

Exemple:

```text
159 linii / 4 = 39,750
38 linii / 4 = 9,500
200 linii / 4 = 50,000
```

Greutatea medie este o formula separata:

```text
Greutate medie = Kg total / (Buc total / 4)
```

Pretul mediu este calculat astfel:

```text
Pret mediu = Valoare / Kg cu pret
```

Raportul `Trasabilitate+Pret` contine numai LOT-urile din transferurile datei
tinta care exista atat in trasabilitate, cat si in catalogul de pret. Data lor
de abatorizare poate fi anterioara datei transferului.

## 8. Rulare manuala pentru test

O singura scanare a folderelor:

```powershell
cd "C:\Users\Marius\Desktop\VIFTransferWatcher_1.6.5_windows_amd64"
.\vif_watcher.exe once
```

Rulare continua in consola, utila pentru observarea mesajelor:

```powershell
.\vif_watcher.exe run
```

Oprirea modului consola se face cu `Ctrl+C`.

Procesarea manuala a unui set, fara mutarea surselor:

```powershell
.\vif_watcher.exe process `
  --transfer "C:\cale\TR1_2.pdf;C:\cale\TR1_3.pdf" `
  --trasabilitate "C:\cale\RAPTRAS2-general.pdf" `
  --pret "C:\cale\VITA3-general.pdf" `
  --output "C:\cale\rapoarte finale"
```

Procesarea manuala numai pentru Trasabilitate + pret:

```powershell
.\vif_watcher.exe process-prices `
  --trasabilitate "C:\cale\RAPTRAS2-general.pdf" `
  --pret "C:\cale\VITA3-general.pdf" `
  --transfer "C:\cale\TR1_2.pdf;C:\cale\TR1_3.pdf" `
  --output "C:\cale\rapoarte finale"
```

`--transfer` este optional. Programul foloseste ziua transferului numai daca
aceasta exista in RAPTRAS2; in caz contrar foloseste automat ultima zi reala
de sacrificare si scrie un avertisment in log.

## 9. Loguri si diagnostic

Logurile sunt salvate in:

```text
VIFTransferWatcher_1.6.5_windows_amd64\logs
```

Citirea ultimelor mesaje din PowerShell:

```powershell
Get-ChildItem ".\logs\*.log" |
  Sort-Object LastWriteTime |
  Select-Object -Last 1 |
  Get-Content -Tail 50
```

Mesajele `INFO` descriu procesarea normala. Mesajele `ERROR` trebuie citite
inainte de a modifica sau sterge sursele.

## 10. Erori frecvente

### Executabilul nu este recunoscut

Mesaj:

```text
The term '.\vif_watcher.exe' is not recognized
```

Cauza: PowerShell nu este in folderul programului.

Rezolvare:

```powershell
cd "C:\Users\Marius\Desktop\VIFTransferWatcher_1.6.5_windows_amd64"
.\vif_watcher.exe version
```

### Set ambiguu: mai multe RAPTRAS2

Cauza: in folderul de trasabilitate exista raportul general si unul sau mai
multe rapoarte zilnice.

Rezolvare: pastrati un singur RAPTRAS2 general in folderul de intrare.

### LIPSA TRASA

Cauza: intervalul RAPTRAS2 nu include data LOT-ului sau LOT-ul lipseste efectiv
din raportul VIF.

Rezolvare: regenerati RAPTRAS2 pe un interval mai larg si verificati LOT-ul in
PDF-ul sursa.

### FARA PRET

Cauza: raportul de pret nu include LOT-ul respectiv.

Rezolvare: extindeti intervalul raportului de pret pana include data LOT-ului.

### Raportul nu apare

Verificati:

- serviciul este `Running`;
- PDF-ul corect se afla in fiecare folder de intrare;
- exista exact un RAPTRAS2;
- codurile din PDF sunt `MVTRMUL1`, `RAPTRAS2`, `VITA3` sau `STVACTAA`;
- fisierul nu este inca deschis sau copiat partial;
- ultimele mesaje din `logs`.

## 11. Oprire si dezinstalare

```powershell
cd "C:\Users\Marius\Desktop\VIFTransferWatcher_1.6.5_windows_amd64"
.\vif_watcher.exe stop
.\vif_watcher.exe uninstall
```

Oprirea serviciului nu sterge rapoartele, sursele arhivate sau configuratia.

## 12. Reguli de siguranta operationala

- Nu stergeti manual folderul `processed` sau subfolderul `.vif-state`.
- Nu modificati PDF-urile dupa ce au fost puse in folderele de intrare.
- Nu reutilizati simultan raportul zilnic si raportul general de trasabilitate.
- Nu folositi rapoarte finale care afiseaza `LIPSA TRASA` sau `FARA PRET` fara
  verificare.
- Pastrati o copie de siguranta a folderului programului inainte de actualizare.
- Folositi versiunea `1.6.5`; versiunile anterioare sunt depasite.
