--
-- PostgreSQL database dump
--

-- Dumped from database version 16.8
-- Dumped by pg_dump version 16.8

SET statement_timeout = 0;
SET lock_timeout = 0;
SET idle_in_transaction_session_timeout = 0;
SET client_encoding = 'UTF8';
SET standard_conforming_strings = on;
SELECT pg_catalog.set_config('search_path', '', false);
SET check_function_bodies = false;
SET xmloption = content;
SET client_min_messages = warning;
SET row_security = off;

SET default_tablespace = '';

SET default_table_access_method = heap;

--
-- Name: data_version; Type: TABLE; Schema: public; Owner: quantlab
--

CREATE TABLE public.data_version (
    version character varying(32) NOT NULL,
    description text,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


ALTER TABLE public.data_version OWNER TO quantlab;

--
-- Name: factor_data; Type: TABLE; Schema: public; Owner: quantlab
--

CREATE TABLE public.factor_data (
    stock_code character varying(32) NOT NULL,
    trade_date date NOT NULL,
    factor_name character varying(64) NOT NULL,
    factor_value numeric(20,6),
    data_version character varying(32) DEFAULT ''::character varying NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


ALTER TABLE public.factor_data OWNER TO quantlab;

--
-- Name: financial_statement; Type: TABLE; Schema: public; Owner: quantlab
--

CREATE TABLE public.financial_statement (
    stock_code character varying(32) NOT NULL,
    report_date date NOT NULL,
    report_type character varying(16) NOT NULL,
    revenue numeric(20,4),
    net_profit numeric(20,4),
    total_assets numeric(20,4),
    total_liabilities numeric(20,4),
    net_assets numeric(20,4),
    operating_cash_flow numeric(20,4),
    investing_cash_flow numeric(20,4),
    financing_cash_flow numeric(20,4),
    data_version character varying(32) DEFAULT ''::character varying NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    basic_eps numeric(20,6),
    diluted_eps numeric(20,6)
);


ALTER TABLE public.financial_statement OWNER TO quantlab;

--
-- Name: index_bar; Type: TABLE; Schema: public; Owner: quantlab
--

CREATE TABLE public.index_bar (
    index_code character varying(32) NOT NULL,
    trade_date date NOT NULL,
    open_price numeric(20,6),
    high_price numeric(20,6),
    low_price numeric(20,6),
    close_price numeric(20,6),
    volume bigint,
    amount numeric(20,4),
    data_version character varying(32) DEFAULT ''::character varying NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


ALTER TABLE public.index_bar OWNER TO quantlab;

--
-- Name: market_bar; Type: TABLE; Schema: public; Owner: quantlab
--

CREATE TABLE public.market_bar (
    stock_code character varying(32) NOT NULL,
    trade_date date NOT NULL,
    period character varying(8) NOT NULL,
    open_price numeric(20,6),
    high_price numeric(20,6),
    low_price numeric(20,6),
    close_price numeric(20,6),
    volume bigint,
    amount numeric(20,4),
    adj_factor numeric(20,6),
    data_version character varying(32) DEFAULT ''::character varying NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


ALTER TABLE public.market_bar OWNER TO quantlab;

--
-- Name: security; Type: TABLE; Schema: public; Owner: quantlab
--

CREATE TABLE public.security (
    id bigint NOT NULL,
    stock_code character varying(32) NOT NULL,
    stock_name character varying(128),
    market character varying(8) DEFAULT 'CN'::character varying NOT NULL,
    exchange character varying(32),
    asset_type character varying(16) DEFAULT 'STOCK'::character varying NOT NULL,
    industry character varying(128),
    listing_date date,
    delisting_date date,
    status character varying(16) DEFAULT 'LISTED'::character varying NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);


ALTER TABLE public.security OWNER TO quantlab;

--
-- Name: security_id_seq; Type: SEQUENCE; Schema: public; Owner: quantlab
--

CREATE SEQUENCE public.security_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.security_id_seq OWNER TO quantlab;

--
-- Name: security_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: quantlab
--

ALTER SEQUENCE public.security_id_seq OWNED BY public.security.id;


--
-- Name: trading_calendar; Type: TABLE; Schema: public; Owner: quantlab
--

CREATE TABLE public.trading_calendar (
    trade_date date NOT NULL,
    is_open boolean NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


ALTER TABLE public.trading_calendar OWNER TO quantlab;

--
-- Name: security id; Type: DEFAULT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.security ALTER COLUMN id SET DEFAULT nextval('public.security_id_seq'::regclass);


--
-- Name: data_version data_version_pkey; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.data_version
    ADD CONSTRAINT data_version_pkey PRIMARY KEY (version);


--
-- Name: market_bar market_bar_pkey; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.market_bar
    ADD CONSTRAINT market_bar_pkey PRIMARY KEY (stock_code, trade_date, period);


--
-- Name: security security_pkey; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.security
    ADD CONSTRAINT security_pkey PRIMARY KEY (id);


--
-- Name: trading_calendar trading_calendar_pkey; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.trading_calendar
    ADD CONSTRAINT trading_calendar_pkey PRIMARY KEY (trade_date);


--
-- Name: idx_market_bar_code_date; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE INDEX idx_market_bar_code_date ON public.market_bar USING btree (stock_code, trade_date DESC);


--
-- Name: idx_security_market; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE INDEX idx_security_market ON public.security USING btree (market, asset_type);


--
-- Name: uq_factor_data; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE UNIQUE INDEX uq_factor_data ON public.factor_data USING btree (stock_code, trade_date, factor_name, data_version);


--
-- Name: uq_financial_statement; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE UNIQUE INDEX uq_financial_statement ON public.financial_statement USING btree (stock_code, report_date, report_type, data_version);


--
-- Name: uq_index_bar; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE UNIQUE INDEX uq_index_bar ON public.index_bar USING btree (index_code, trade_date, data_version);


--
-- Name: uq_market_bar; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE UNIQUE INDEX uq_market_bar ON public.market_bar USING btree (stock_code, trade_date, period, data_version);


--
-- Name: uq_security_code; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE UNIQUE INDEX uq_security_code ON public.security USING btree (stock_code);


--
-- PostgreSQL database dump complete
--

