-- Dane do wolnego zapytania: aplikacja grupuje wszystkie pary wierszy tabeli (CROSS JOIN i GROUP BY),
-- więc czas zapytania rośnie z kwadratem liczby wierszy ustawionej w generate_series.
CREATE TABLE liczby (
  n INT PRIMARY KEY,
  v INT NOT NULL
);

INSERT INTO liczby (n, v)
SELECT n, (n * 7919) % 1000 FROM generate_series(1, 7600) AS n;
