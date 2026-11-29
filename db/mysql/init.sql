-- Dane do wolnego zapytania: aplikacja grupuje wszystkie pary wierszy tabeli (CROSS JOIN i GROUP BY),
-- więc czas zapytania rośnie z kwadratem liczby wierszy ustawionej w warunku n <= 5300.
CREATE TABLE liczby (
  n INT PRIMARY KEY,
  v INT NOT NULL
);

-- Cyfry 0-9 połączone ze sobą 4 razy dają liczby 1-10000, bez rekurencji, której limity różnią MySQL i MariaDB
CREATE TABLE cyfry (d INT NOT NULL);
INSERT INTO cyfry VALUES (0), (1), (2), (3), (4), (5), (6), (7), (8), (9);

INSERT INTO liczby (n, v)
SELECT n, (n * 7919) % 1000
FROM (
  SELECT a.d + 10 * b.d + 100 * c.d + 1000 * e.d + 1 AS n
  FROM cyfry a, cyfry b, cyfry c, cyfry e
) seria
WHERE n <= 5300;

DROP TABLE cyfry;
