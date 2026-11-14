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
-- Name: backtest_explain_log; Type: TABLE; Schema: public; Owner: quantlab
--

CREATE TABLE public.backtest_explain_log (
    job_id bigint NOT NULL,
    trade_date date NOT NULL,
    universe_size integer DEFAULT 0 NOT NULL,
    evaluated boolean DEFAULT false NOT NULL,
    execution_mode character varying(32) NOT NULL,
    rebalance_reason character varying(64),
    buy_signals jsonb DEFAULT '[]'::jsonb NOT NULL,
    sell_signals jsonb DEFAULT '[]'::jsonb NOT NULL,
    ranking_signals jsonb DEFAULT '[]'::jsonb NOT NULL,
    submitted_orders jsonb DEFAULT '[]'::jsonb NOT NULL,
    matched_orders jsonb DEFAULT '[]'::jsonb NOT NULL,
    trades jsonb DEFAULT '[]'::jsonb NOT NULL,
    cash numeric(20,2) DEFAULT 0 NOT NULL,
    market_value numeric(20,2) DEFAULT 0 NOT NULL,
    total_asset numeric(20,2) DEFAULT 0 NOT NULL,
    position_count integer DEFAULT 0 NOT NULL
);


ALTER TABLE public.backtest_explain_log OWNER TO quantlab;

--
-- Name: backtest_job; Type: TABLE; Schema: public; Owner: quantlab
--

CREATE TABLE public.backtest_job (
    id bigint NOT NULL,
    user_id bigint,
    strategy_id bigint,
    version_id bigint,
    name character varying(255),
    formula text NOT NULL,
    universe text[] NOT NULL,
    benchmark character varying(64),
    data_version character varying(32),
    initial_capital numeric(20,2) NOT NULL,
    start_date date NOT NULL,
    end_date date NOT NULL,
    status character varying(32) DEFAULT 'CREATED'::character varying NOT NULL,
    error_message text,
    config jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    started_at timestamp with time zone,
    finished_at timestamp with time zone,
    progress double precision DEFAULT 0 NOT NULL
);


ALTER TABLE public.backtest_job OWNER TO quantlab;

--
-- Name: backtest_job_id_seq; Type: SEQUENCE; Schema: public; Owner: quantlab
--

CREATE SEQUENCE public.backtest_job_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.backtest_job_id_seq OWNER TO quantlab;

--
-- Name: backtest_job_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: quantlab
--

ALTER SEQUENCE public.backtest_job_id_seq OWNED BY public.backtest_job.id;


--
-- Name: backtest_order; Type: TABLE; Schema: public; Owner: quantlab
--

CREATE TABLE public.backtest_order (
    id bigint NOT NULL,
    job_id bigint NOT NULL,
    stock_code character varying(32) NOT NULL,
    side character varying(8) NOT NULL,
    quantity bigint NOT NULL,
    limit_price numeric(20,4),
    status character varying(16) NOT NULL,
    reason character varying(64),
    submitted_at timestamp with time zone NOT NULL,
    filled_at timestamp with time zone,
    filled_price numeric(20,4),
    filled_qty bigint
);


ALTER TABLE public.backtest_order OWNER TO quantlab;

--
-- Name: backtest_order_id_seq; Type: SEQUENCE; Schema: public; Owner: quantlab
--

CREATE SEQUENCE public.backtest_order_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.backtest_order_id_seq OWNER TO quantlab;

--
-- Name: backtest_order_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: quantlab
--

ALTER SEQUENCE public.backtest_order_id_seq OWNED BY public.backtest_order.id;


--
-- Name: backtest_portfolio_snapshot; Type: TABLE; Schema: public; Owner: quantlab
--

CREATE TABLE public.backtest_portfolio_snapshot (
    job_id bigint NOT NULL,
    trade_date date NOT NULL,
    cash numeric(20,2) NOT NULL,
    market_value numeric(20,2) NOT NULL,
    total_asset numeric(20,2) NOT NULL,
    positions jsonb DEFAULT '[]'::jsonb NOT NULL
);


ALTER TABLE public.backtest_portfolio_snapshot OWNER TO quantlab;

--
-- Name: backtest_report; Type: TABLE; Schema: public; Owner: quantlab
--

CREATE TABLE public.backtest_report (
    job_id bigint NOT NULL,
    start_date date NOT NULL,
    end_date date NOT NULL,
    initial_capital numeric(20,2) NOT NULL,
    final_asset numeric(20,2) NOT NULL,
    total_return numeric(10,6) NOT NULL,
    annual_return numeric(10,6) NOT NULL,
    volatility numeric(10,6) NOT NULL,
    sharpe_ratio numeric(10,6) NOT NULL,
    max_drawdown numeric(10,6) NOT NULL,
    win_rate numeric(10,6) NOT NULL,
    trade_count integer DEFAULT 0 NOT NULL,
    equity_curve jsonb DEFAULT '[]'::jsonb NOT NULL,
    generated_at timestamp with time zone DEFAULT now() NOT NULL
);


ALTER TABLE public.backtest_report OWNER TO quantlab;

--
-- Name: backtest_trade; Type: TABLE; Schema: public; Owner: quantlab
--

CREATE TABLE public.backtest_trade (
    id bigint NOT NULL,
    job_id bigint NOT NULL,
    order_id bigint NOT NULL,
    stock_code character varying(32) NOT NULL,
    side character varying(8) NOT NULL,
    quantity bigint NOT NULL,
    price numeric(20,4) NOT NULL,
    commission numeric(20,4) DEFAULT 0 NOT NULL,
    stamp_duty numeric(20,4) DEFAULT 0 NOT NULL,
    slippage numeric(20,4) DEFAULT 0 NOT NULL,
    trade_time timestamp with time zone NOT NULL
);


ALTER TABLE public.backtest_trade OWNER TO quantlab;

--
-- Name: backtest_trade_id_seq; Type: SEQUENCE; Schema: public; Owner: quantlab
--

CREATE SEQUENCE public.backtest_trade_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.backtest_trade_id_seq OWNER TO quantlab;

--
-- Name: backtest_trade_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: quantlab
--

ALTER SEQUENCE public.backtest_trade_id_seq OWNED BY public.backtest_trade.id;


--
-- Name: backtest_job id; Type: DEFAULT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.backtest_job ALTER COLUMN id SET DEFAULT nextval('public.backtest_job_id_seq'::regclass);


--
-- Name: backtest_order id; Type: DEFAULT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.backtest_order ALTER COLUMN id SET DEFAULT nextval('public.backtest_order_id_seq'::regclass);


--
-- Name: backtest_trade id; Type: DEFAULT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.backtest_trade ALTER COLUMN id SET DEFAULT nextval('public.backtest_trade_id_seq'::regclass);


--
-- Name: backtest_explain_log backtest_explain_log_pkey; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.backtest_explain_log
    ADD CONSTRAINT backtest_explain_log_pkey PRIMARY KEY (job_id, trade_date);


--
-- Name: backtest_job backtest_job_pkey; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.backtest_job
    ADD CONSTRAINT backtest_job_pkey PRIMARY KEY (id);


--
-- Name: backtest_order backtest_order_pkey; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.backtest_order
    ADD CONSTRAINT backtest_order_pkey PRIMARY KEY (id);


--
-- Name: backtest_portfolio_snapshot backtest_portfolio_snapshot_pkey; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.backtest_portfolio_snapshot
    ADD CONSTRAINT backtest_portfolio_snapshot_pkey PRIMARY KEY (job_id, trade_date);


--
-- Name: backtest_report backtest_report_pkey; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.backtest_report
    ADD CONSTRAINT backtest_report_pkey PRIMARY KEY (job_id);


--
-- Name: backtest_trade backtest_trade_pkey; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.backtest_trade
    ADD CONSTRAINT backtest_trade_pkey PRIMARY KEY (id);


--
-- Name: idx_backtest_explain_log_job_date; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE INDEX idx_backtest_explain_log_job_date ON public.backtest_explain_log USING btree (job_id, trade_date);


--
-- Name: idx_backtest_job_status; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE INDEX idx_backtest_job_status ON public.backtest_job USING btree (status);


--
-- Name: idx_backtest_job_started_at; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE INDEX idx_backtest_job_started_at ON public.backtest_job USING btree (started_at) WHERE started_at IS NOT NULL;


--
-- Name: idx_backtest_job_strategy; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE INDEX idx_backtest_job_strategy ON public.backtest_job USING btree (strategy_id, created_at DESC);


--
-- Name: idx_backtest_job_user; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE INDEX idx_backtest_job_user ON public.backtest_job USING btree (user_id, created_at DESC);


--
-- Name: idx_backtest_order_job; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE INDEX idx_backtest_order_job ON public.backtest_order USING btree (job_id, submitted_at);


--
-- Name: idx_backtest_trade_job; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE INDEX idx_backtest_trade_job ON public.backtest_trade USING btree (job_id, trade_time);


--
-- Name: backtest_explain_log backtest_explain_log_job_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.backtest_explain_log
    ADD CONSTRAINT backtest_explain_log_job_id_fkey FOREIGN KEY (job_id) REFERENCES public.backtest_job(id) ON DELETE CASCADE;


--
-- Name: backtest_order backtest_order_job_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.backtest_order
    ADD CONSTRAINT backtest_order_job_id_fkey FOREIGN KEY (job_id) REFERENCES public.backtest_job(id) ON DELETE CASCADE;


--
-- Name: backtest_portfolio_snapshot backtest_portfolio_snapshot_job_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.backtest_portfolio_snapshot
    ADD CONSTRAINT backtest_portfolio_snapshot_job_id_fkey FOREIGN KEY (job_id) REFERENCES public.backtest_job(id) ON DELETE CASCADE;


--
-- Name: backtest_report backtest_report_job_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.backtest_report
    ADD CONSTRAINT backtest_report_job_id_fkey FOREIGN KEY (job_id) REFERENCES public.backtest_job(id) ON DELETE CASCADE;


--
-- Name: backtest_trade backtest_trade_job_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.backtest_trade
    ADD CONSTRAINT backtest_trade_job_id_fkey FOREIGN KEY (job_id) REFERENCES public.backtest_job(id) ON DELETE CASCADE;


--
-- Name: backtest_trade backtest_trade_order_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.backtest_trade
    ADD CONSTRAINT backtest_trade_order_id_fkey FOREIGN KEY (order_id) REFERENCES public.backtest_order(id);


--
-- PostgreSQL database dump complete
--
