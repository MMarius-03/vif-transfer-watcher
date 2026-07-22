# Changelog

## 1.2.0 - 2026-07-22

- Pastreaza trasabilitatea comuna intre rularile `SC1->SC2` si `SC1->SC3`.
- Arhiveaza trasabilitatea numai dupa finalizarea ambelor transferuri cerute.
- Persista progresul si recupereaza mutarea dupa o inchidere neasteptata.
- Curata backup-ul precedent o singura data pentru fiecare trasabilitate noua.

## 1.1.0 - 2026-07-20

- Pastreaza numai sursele ultimei rulari reusite.
- Curata backup-ul precedent numai dupa validarea noilor rapoarte.
- Adauga testul de succesiune ziua 3 / ziua 4.
- Recupereaza transferul ramas singur dupa o mutare intrerupta.
- Adauga distributie Windows reproductibila.

## 1.0.0 - 2026-07-20

- Parsare transfer si trasabilitate VIF.
- Corelare LOT cu numar de abatorizare.
- Generare PDF atomica si validata.
- Serviciu Windows, protectie anti-duplicat si recuperare dupa intrerupere.
