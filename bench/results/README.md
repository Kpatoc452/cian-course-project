# Планы PostgreSQL и результаты замеров

Владелец 1, период [2025-02-01, 2025-02-08), LIMIT 100, OFFSET 0. Прогревов на вариант — 2, измерений — 9. В таблице приведён прогон с медианой Execution Time. Время в миллисекундах. Ссылки открывают полные планы.

| Запрос | До, мс | После, мс | До / после | Блоки hit + read до → после | WAL до → после, байт |
|---|---:|---:|---:|---:|---:|
| funnel | [5.506](funnel-before.txt) | [1.110](funnel-after.txt) | 4.96× | 11623 → 329 | 0 → 0 |
| demand | [9.995](demand-before.txt) | [0.474](demand-after.txt) | 21.09× | 18670 → 305 | 0 → 0 |
| cancellations | [12.699](cancellations-before.txt) | [0.335](cancellations-after.txt) | 37.91× | 1661 → 467 | 0 → 0 |
| performance | [22.782](performance-before.txt) | [23.021](performance-after.txt) | 0.99× | 3124 → 3181 | 0 → 0 |
| insert_applications | [15.733](insert_applications-before.txt) | [16.163](insert_applications-after.txt) | 0.97× | 4531 → 6034 | 176737 → 229377 |
| insert_contracts | [35.446](insert_contracts-before.txt) | [36.252](insert_contracts-after.txt) | 0.98× | 13242 → 14594 | 205672 → 256174 |

[Все замеры](samples.csv) · [Параметры PostgreSQL и число строк](environment.json)

Размер новых индексов после тестов записи — applications_submitted_listing_idx: 11427840 bytes, contracts_start_apartment_idx: 6807552 bytes.

SHA-256 полных результатов до и после совпали.

```
ce7ae554128112fc400ea1011ae85951f9d8b594db68c839567a0faf4d68080a  funnel
41570cc6ea647933179b008aff3540fa6d29a794a9c2b3a5bfbc55ab3fec244f  demand
ecef8c5313f930e6d7d3390878bcc324617bfcdc6d894c5149f4cde3f43bd697  cancellations
9df715e6baa9fbef987e1a6192350351a9b6612b9d06946625ff1dd75443e481  performance
```
