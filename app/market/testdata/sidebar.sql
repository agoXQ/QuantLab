-- One connection only. No permanent schema or data is needed.
CREATE TEMP TABLE security (
    id bigint PRIMARY KEY, stock_code text UNIQUE, stock_name text,
    exchange text, market text DEFAULT 'CN', asset_type text DEFAULT 'STOCK',
    industry text, listing_date date, delisting_date date, status text
);
INSERT INTO pg_temp.security (id, stock_code, stock_name, exchange) VALUES
    (1,'600232','金鹰股份','SSE'),
    (2,'002493','荣盛石化','SZSE'),
    (3,'002654','万润科技','SZSE'),
    (4,'600466','600466',NULL),
    (5,'920001','北交样本','BSE'),
    (6,'000620','盈新发展','SZSE'),
    (7,'600467','缺失样本',''),
    (8,'600468','未知样本','OTHER');
INSERT INTO pg_temp.security (id, stock_code, stock_name, exchange)
SELECT i*3+6, (600700+i)::text, '沪样本' || i, 'SSE' FROM generate_series(1,18) i
UNION ALL
SELECT i*3+7, lpad((2000+i)::text,6,'0'), 'Ab%_' || i, 'SZSE' FROM generate_series(1,18) i
UNION ALL
SELECT i*3+8, (920100+i)::text, '北样本' || i, 'BSE' FROM generate_series(1,18) i;
