# VIF Transfer Watcher

**VIF: DA**

Serviciu Windows scris în Go care urmărește rapoarte PDF VIF și generează
automat rapoarte finale de transfer, trasabilitate și preț.

## Ce face

- urmărește folderele pentru `MVTRMUL1`, `RAPTRAS2`, `STVACTAA` și `VITA3`;
- corelează documentele după codul LOT și data transferului;
- generează rapoarte `TR1_2` și `TR1_3`;
- arhivează sursele procesate și păstrează stare persistentă pentru a evita
  dublurile;
- poate rula continuu, o singură scanare sau ca serviciu Windows.

Este aplicație VIF operațională. Necesită configurare atentă a folderelor de
intrare/ieșire și nu trebuie conectată la date de producție fără aprobare.
