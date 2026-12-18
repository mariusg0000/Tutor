# Scrie primul tău program

## Goals
- Înțelege cum funcționează instrucțiunile, print, variabilele, atribuirea și comentariile.
- Stochează valori numerice și text în variabile.
- Afișează mesaje și valorile variabilelor.
- Urmărește programul de sus în jos.

## Concepts
- Instrucțiuni
- Comentarii
- Variabile
- Atribuire
- print

## Learning Path
### Step 1 — Învață cum dă un program instrucțiuni
**Explanation:** Un program este o succesiune de instrucțiuni pe care Python le urmează de sus în jos. `print(...)` este o instrucțiune care îi cere lui Python să afișeze o valoare în Consolă; parantezele conțin ceea ce trebuie să afișeze print, iar ghilimelele îi spun lui Python că anumite caractere, precum `Hello!`, sunt text, nu numele unei variabile.
**Task:** Discută exemplul `print("A robot waves!")`: identifică instrucțiunea, parantezele, valoarea textului și ce schimbă ghilimelele.
**Checkpoint:** Cursantul poate explica de ce mesajul are nevoie de ghilimele și poate prezice ce ar afișa exemplul.
**Hint:** Compară `"A robot waves!"`, care este text, cu un cuvânt fără ghilimele, pe care Python l-ar trata ca pe un nume.

### Step 2 — Învață cum stochează variabilele valori
**Explanation:** O variabilă este un nume care permite unui program să rețină o valoare. În `pet = "fox"`, `pet` este numele variabilei, `=` stochează sub acel nume valoarea din dreapta, iar ghilimelele transformă `fox` în text; în `jumps = 3`, `3` fără ghilimele este un număr care poate fi folosit în calcule.
**Task:** Explică ce reține Python după cele două atribuiri-exemplu și de ce doar una dintre valori folosește ghilimele.
**Checkpoint:** Cursantul poate deosebi numele variabilelor de valorile lor, poate explica atribuirea și poate identifica valorile text și numerice.
**Hint:** Citește `=` aici ca „stochează valoarea din dreapta folosind numele din stânga”.

### Step 3 — Învață ordinea execuției și comentariile
**Explanation:** Python execută câte o instrucțiune, de la primul rând până la ultimul. Un rând care începe cu `#` este un comentariu pentru oamenii care citesc programul, așa că Python îl ignoră în timpul execuției.
**Task:** Prezice ordinea mesajelor vizibile din `print("First")`, `# A note`, `print("Second")` și explică ce se întâmplă cu comentariul.
**Checkpoint:** Cursantul prezice ambele mesaje în ordine și explică faptul că acel comentariu nu produce nicio afișare în Consolă.
**Hint:** Urmărește doar instrucțiunile executabile, de sus în jos.

### Step 4 — Aplică print cu propriul salut
**Explanation:** Acum cursantul poate aplica sintaxa print unei noi valori text, aleasă de el.
**Task:** Scrie și rulează o instrucțiune print care afișează un salut scurt.
**Checkpoint:** Consola afișează salutul cursantului fără o eroare de nume nedefinit sau de sintaxă.
**Hint:** Pune textul salutului între ghilimele pereche și apoi în parantezele lui print.

### Step 5 — Aplică variabilele și afișarea cu etichete
**Explanation:** Afișarea unei etichete între ghilimele lângă o variabilă face rezultatul ușor de înțeles: eticheta este text literal, iar numele variabilei fără ghilimele recuperează valoarea stocată.
**Task:** Creează o variabilă text pentru un nume și o variabilă numerică pentru o vârstă, apoi afișează o etichetă clară și fiecare variabilă.
**Checkpoint:** Variables arată tipurile corecte, text și număr, iar Consola identifică ambele valori stocate.
**Hint:** Separă o etichetă între ghilimele și un nume de variabilă fără ghilimele cu o virgulă în interiorul lui print.

### Step 6 — Completează programul ordonat
**Explanation:** Instrucțiunile, variabilele, afișarea și comentariile pot lucra împreună într-un singur program a cărui ordine este intenționată.
**Task:** Adaugă un comentariu util și un mesaj afișat la final, în partea de jos, apoi prezice și rulează programul complet.
**Checkpoint:** Salutul, valorile etichetate și mesajul final apar în ordinea dorită, iar comentariul nu apare.
**Hint:** Pune `#` înaintea notei pentru cititor și păstrează ultimul print ca ultimă instrucțiune executabilă.

## Starter Code
```python
# Scrie mai jos primul tău program.
```

## Completion Criteria
- Explică rolurile lui print, ale parantezelor, ghilimelelor, variabilelor, atribuirii și comentariilor
- Afișează un salut
- Atribuie o valoare text și o valoare numerică unor variabile
- Afișează ambele valori ale variabilelor cu etichete clare
- Include un comentariu și un mesaj final în ordinea corectă de execuție

## Tutor Guidance
Predă pașii 1–3 prin explicații scurte, potrivite vârstei, discuții și exemple distincte înainte de a cere cod pentru lecție. Verifică înțelegerea prin predicții și explicații, nu prin „Ai înțeles?”. La pașii 4–6, lasă cursantul să aleagă valorile și să scrie soluția. Folosește read_code și run_code pentru a verifica codul real, Variables și afișarea din Consolă și reia conceptul relevant când o eroare arată o neînțelegere. Exemplele pot demonstra sintaxa, dar nu trebuie să ofere programul complet al lecției.
