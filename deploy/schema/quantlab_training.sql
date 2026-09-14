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
-- Name: training_accounts; Type: TABLE; Schema: public; Owner: quantlab
--

CREATE TABLE public.training_accounts (
    id bigint NOT NULL,
    user_id bigint NOT NULL,
    cash numeric(20,4) DEFAULT 100000 NOT NULL,
    frozen_cash numeric(20,4) DEFAULT 0 NOT NULL,
    total_asset numeric(20,4) DEFAULT 100000 NOT NULL,
    cumulative_profit numeric(20,4) DEFAULT 0 NOT NULL,
    cumulative_return numeric(20,8) DEFAULT 0 NOT NULL,
    training_count bigint DEFAULT 0 NOT NULL,
    win_count bigint DEFAULT 0 NOT NULL,
    loss_count bigint DEFAULT 0 NOT NULL,
    bankrupt_count bigint DEFAULT 0 NOT NULL,
    max_drawdown numeric(20,8) DEFAULT 0 NOT NULL,
    total_trade_count bigint DEFAULT 0 NOT NULL,
    avg_holding_days numeric(20,4) DEFAULT 0 NOT NULL,
    profit_loss_ratio numeric(20,8),
    status character varying(32) DEFAULT 'ACTIVE'::character varying NOT NULL,
    version bigint DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);


ALTER TABLE public.training_accounts OWNER TO quantlab;

--
-- Name: training_accounts_id_seq; Type: SEQUENCE; Schema: public; Owner: quantlab
--

CREATE SEQUENCE public.training_accounts_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.training_accounts_id_seq OWNER TO quantlab;

--
-- Name: training_accounts_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: quantlab
--

ALTER SEQUENCE public.training_accounts_id_seq OWNED BY public.training_accounts.id;


--
-- Name: training_opportunities; Type: TABLE; Schema: public; Owner: quantlab
--

CREATE TABLE public.training_opportunities (
    id bigint NOT NULL,
    opportunity_id character varying(64) NOT NULL,
    batch_id character varying(64) NOT NULL,
    user_id bigint NOT NULL,
    symbol character varying(32) NOT NULL,
    security_name character varying(128) NOT NULL,
    exchange character varying(32) NOT NULL,
    market character varying(32) NOT NULL,
    start_trade_date date NOT NULL,
    end_trade_date date NOT NULL,
    preload_start_date date NOT NULL,
    bar_count integer NOT NULL,
    sequence_no integer NOT NULL,
    blind_mode boolean DEFAULT false NOT NULL,
    status character varying(32) NOT NULL,
    session_id character varying(64),
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);


ALTER TABLE public.training_opportunities OWNER TO quantlab;

--
-- Name: training_opportunities_id_seq; Type: SEQUENCE; Schema: public; Owner: quantlab
--

CREATE SEQUENCE public.training_opportunities_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.training_opportunities_id_seq OWNER TO quantlab;

--
-- Name: training_opportunities_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: quantlab
--

ALTER SEQUENCE public.training_opportunities_id_seq OWNED BY public.training_opportunities.id;


--
-- Name: training_opportunity_batches; Type: TABLE; Schema: public; Owner: quantlab
--

CREATE TABLE public.training_opportunity_batches (
    id bigint NOT NULL,
    batch_id character varying(64) NOT NULL,
    user_id bigint NOT NULL,
    mode character varying(32) NOT NULL,
    formula_id character varying(64),
    market character varying(32) DEFAULT 'CN_A'::character varying NOT NULL,
    exchange character varying(32),
    selected_date date,
    adjustment_type character varying(32),
    bar_count integer NOT NULL,
    filter_config jsonb DEFAULT '{}'::jsonb NOT NULL,
    fee_config jsonb DEFAULT '{}'::jsonb NOT NULL,
    order_config jsonb DEFAULT '{}'::jsonb NOT NULL,
    margin_config jsonb DEFAULT '{}'::jsonb NOT NULL,
    status character varying(32) NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    source_strategy_id bigint DEFAULT 0 NOT NULL,
    source_version_id bigint DEFAULT 0 NOT NULL
);


ALTER TABLE public.training_opportunity_batches OWNER TO quantlab;

--
-- Name: training_opportunity_batches_id_seq; Type: SEQUENCE; Schema: public; Owner: quantlab
--

CREATE SEQUENCE public.training_opportunity_batches_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.training_opportunity_batches_id_seq OWNER TO quantlab;

--
-- Name: training_opportunity_batches_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: quantlab
--

ALTER SEQUENCE public.training_opportunity_batches_id_seq OWNED BY public.training_opportunity_batches.id;


--
-- Name: training_orders; Type: TABLE; Schema: public; Owner: quantlab
--

CREATE TABLE public.training_orders (
    id bigint NOT NULL,
    order_id character varying(64) NOT NULL,
    client_order_id character varying(128),
    session_id character varying(64) NOT NULL,
    user_id bigint NOT NULL,
    symbol character varying(32) NOT NULL,
    side character varying(16) NOT NULL,
    order_type character varying(32) NOT NULL,
    price numeric(20,4),
    quantity bigint NOT NULL,
    hand_count bigint NOT NULL,
    stage character varying(32) NOT NULL,
    bar_index integer NOT NULL,
    trade_date date NOT NULL,
    time_in_force character varying(16) NOT NULL,
    status character varying(32) NOT NULL,
    frozen_cash numeric(20,4) DEFAULT 0 NOT NULL,
    frozen_quantity bigint DEFAULT 0 NOT NULL,
    reject_reason character varying(512),
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    cancelled_at timestamp with time zone,
    filled_at timestamp with time zone
);


ALTER TABLE public.training_orders OWNER TO quantlab;

--
-- Name: training_orders_id_seq; Type: SEQUENCE; Schema: public; Owner: quantlab
--

CREATE SEQUENCE public.training_orders_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.training_orders_id_seq OWNER TO quantlab;

--
-- Name: training_orders_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: quantlab
--

ALTER SEQUENCE public.training_orders_id_seq OWNED BY public.training_orders.id;


--
-- Name: training_positions; Type: TABLE; Schema: public; Owner: quantlab
--

CREATE TABLE public.training_positions (
    id bigint NOT NULL,
    session_id character varying(64) NOT NULL,
    user_id bigint NOT NULL,
    symbol character varying(32) NOT NULL,
    total_quantity bigint DEFAULT 0 NOT NULL,
    available_quantity bigint DEFAULT 0 NOT NULL,
    frozen_quantity bigint DEFAULT 0 NOT NULL,
    today_buy_quantity bigint DEFAULT 0 NOT NULL,
    cost_amount numeric(20,4) DEFAULT 0 NOT NULL,
    avg_cost_price numeric(20,4) DEFAULT 0 NOT NULL,
    market_value numeric(20,4) DEFAULT 0 NOT NULL,
    unrealized_pnl numeric(20,4) DEFAULT 0 NOT NULL,
    realized_pnl numeric(20,4) DEFAULT 0 NOT NULL,
    last_trade_date date,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);


ALTER TABLE public.training_positions OWNER TO quantlab;

--
-- Name: training_positions_id_seq; Type: SEQUENCE; Schema: public; Owner: quantlab
--

CREATE SEQUENCE public.training_positions_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.training_positions_id_seq OWNER TO quantlab;

--
-- Name: training_positions_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: quantlab
--

ALTER SEQUENCE public.training_positions_id_seq OWNED BY public.training_positions.id;


--
-- Name: training_ranking_snapshots; Type: TABLE; Schema: public; Owner: quantlab
--

CREATE TABLE public.training_ranking_snapshots (
    snapshot_date date NOT NULL,
    ranking_type integer NOT NULL,
    ranking_period integer NOT NULL,
    user_id bigint NOT NULL,
    rank integer NOT NULL,
    score double precision DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


ALTER TABLE public.training_ranking_snapshots OWNER TO quantlab;

--
-- Name: training_replay_bars; Type: TABLE; Schema: public; Owner: quantlab
--

CREATE TABLE public.training_replay_bars (
    id bigint NOT NULL,
    session_id character varying(64) NOT NULL,
    user_id bigint NOT NULL,
    symbol character varying(32) NOT NULL,
    bar_index integer NOT NULL,
    trade_date date NOT NULL,
    open numeric(20,4) NOT NULL,
    close numeric(20,4) NOT NULL,
    high numeric(20,4) NOT NULL,
    low numeric(20,4) NOT NULL,
    volume numeric(30,4),
    amount numeric(30,4),
    pct_change numeric(20,8),
    limit_up numeric(20,4),
    limit_down numeric(20,4),
    limit_status character varying(32),
    tradable boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


ALTER TABLE public.training_replay_bars OWNER TO quantlab;

--
-- Name: training_replay_bars_id_seq; Type: SEQUENCE; Schema: public; Owner: quantlab
--

CREATE SEQUENCE public.training_replay_bars_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.training_replay_bars_id_seq OWNER TO quantlab;

--
-- Name: training_replay_bars_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: quantlab
--

ALTER SEQUENCE public.training_replay_bars_id_seq OWNED BY public.training_replay_bars.id;


--
-- Name: training_results; Type: TABLE; Schema: public; Owner: quantlab
--

CREATE TABLE public.training_results (
    id bigint NOT NULL,
    result_id character varying(64) NOT NULL,
    session_id character varying(64) NOT NULL,
    user_id bigint NOT NULL,
    symbol character varying(32) NOT NULL,
    security_name character varying(128) NOT NULL,
    market character varying(32) NOT NULL,
    exchange character varying(32) NOT NULL,
    start_trade_date date NOT NULL,
    end_trade_date date NOT NULL,
    initial_asset numeric(20,4) NOT NULL,
    final_asset numeric(20,4) NOT NULL,
    profit_amount numeric(20,4) NOT NULL,
    return_rate numeric(20,8) NOT NULL,
    is_win boolean NOT NULL,
    max_drawdown numeric(20,8) NOT NULL,
    trade_count bigint NOT NULL,
    holding_days bigint NOT NULL,
    profit_loss_ratio numeric(20,8),
    success_rate numeric(20,8),
    total_fee numeric(20,4) NOT NULL,
    forced_liquidation boolean DEFAULT false NOT NULL,
    bankrupt_after_completed boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    completed_at timestamp with time zone DEFAULT now() NOT NULL,
    source_strategy_id bigint DEFAULT 0 NOT NULL,
    source_version_id bigint DEFAULT 0 NOT NULL
);


ALTER TABLE public.training_results OWNER TO quantlab;

--
-- Name: training_results_id_seq; Type: SEQUENCE; Schema: public; Owner: quantlab
--

CREATE SEQUENCE public.training_results_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.training_results_id_seq OWNER TO quantlab;

--
-- Name: training_results_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: quantlab
--

ALTER SEQUENCE public.training_results_id_seq OWNED BY public.training_results.id;


--
-- Name: training_sessions; Type: TABLE; Schema: public; Owner: quantlab
--

CREATE TABLE public.training_sessions (
    id bigint NOT NULL,
    session_id character varying(64) NOT NULL,
    opportunity_id character varying(64) NOT NULL,
    user_id bigint NOT NULL,
    symbol character varying(32) NOT NULL,
    security_name character varying(128) NOT NULL,
    market character varying(32) NOT NULL,
    exchange character varying(32) NOT NULL,
    mode character varying(32) NOT NULL,
    blind_mode boolean DEFAULT false NOT NULL,
    status character varying(32) NOT NULL,
    start_trade_date date NOT NULL,
    end_trade_date date NOT NULL,
    preload_start_date date NOT NULL,
    bar_count integer NOT NULL,
    current_bar_index integer DEFAULT 0 NOT NULL,
    current_stage character varying(32) DEFAULT 'OPEN_STAGE'::character varying NOT NULL,
    initial_asset numeric(20,4) NOT NULL,
    initial_cash numeric(20,4) NOT NULL,
    current_cash numeric(20,4) NOT NULL,
    frozen_cash numeric(20,4) DEFAULT 0 NOT NULL,
    current_asset numeric(20,4) NOT NULL,
    fee_config jsonb DEFAULT '{}'::jsonb NOT NULL,
    order_config jsonb DEFAULT '{}'::jsonb NOT NULL,
    margin_config jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    completed_at timestamp with time zone,
    source_strategy_id bigint DEFAULT 0 NOT NULL,
    source_version_id bigint DEFAULT 0 NOT NULL
);


ALTER TABLE public.training_sessions OWNER TO quantlab;

--
-- Name: training_sessions_id_seq; Type: SEQUENCE; Schema: public; Owner: quantlab
--

CREATE SEQUENCE public.training_sessions_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.training_sessions_id_seq OWNER TO quantlab;

--
-- Name: training_sessions_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: quantlab
--

ALTER SEQUENCE public.training_sessions_id_seq OWNED BY public.training_sessions.id;


--
-- Name: training_snapshots; Type: TABLE; Schema: public; Owner: quantlab
--

CREATE TABLE public.training_snapshots (
    id bigint NOT NULL,
    snapshot_id character varying(64) NOT NULL,
    session_id character varying(64) NOT NULL,
    user_id bigint NOT NULL,
    bar_index integer NOT NULL,
    stage character varying(32) NOT NULL,
    trade_date date NOT NULL,
    cash numeric(20,4) NOT NULL,
    frozen_cash numeric(20,4) NOT NULL,
    position_quantity bigint NOT NULL,
    available_quantity bigint NOT NULL,
    frozen_quantity bigint NOT NULL,
    market_value numeric(20,4) NOT NULL,
    total_asset numeric(20,4) NOT NULL,
    drawdown numeric(20,8) NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


ALTER TABLE public.training_snapshots OWNER TO quantlab;

--
-- Name: training_snapshots_id_seq; Type: SEQUENCE; Schema: public; Owner: quantlab
--

CREATE SEQUENCE public.training_snapshots_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.training_snapshots_id_seq OWNER TO quantlab;

--
-- Name: training_snapshots_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: quantlab
--

ALTER SEQUENCE public.training_snapshots_id_seq OWNED BY public.training_snapshots.id;


--
-- Name: training_trades; Type: TABLE; Schema: public; Owner: quantlab
--

CREATE TABLE public.training_trades (
    id bigint NOT NULL,
    trade_id character varying(64) NOT NULL,
    order_id character varying(64) NOT NULL,
    session_id character varying(64) NOT NULL,
    user_id bigint NOT NULL,
    symbol character varying(32) NOT NULL,
    side character varying(16) NOT NULL,
    price numeric(20,4) NOT NULL,
    quantity bigint NOT NULL,
    amount numeric(20,4) NOT NULL,
    commission numeric(20,4) DEFAULT 0 NOT NULL,
    stamp_tax numeric(20,4) DEFAULT 0 NOT NULL,
    transfer_fee numeric(20,4) DEFAULT 0 NOT NULL,
    total_fee numeric(20,4) DEFAULT 0 NOT NULL,
    stage character varying(32) NOT NULL,
    bar_index integer NOT NULL,
    trade_date date NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


ALTER TABLE public.training_trades OWNER TO quantlab;

--
-- Name: training_trades_id_seq; Type: SEQUENCE; Schema: public; Owner: quantlab
--

CREATE SEQUENCE public.training_trades_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.training_trades_id_seq OWNER TO quantlab;

--
-- Name: training_trades_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: quantlab
--

ALTER SEQUENCE public.training_trades_id_seq OWNED BY public.training_trades.id;


--
-- Name: training_accounts id; Type: DEFAULT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.training_accounts ALTER COLUMN id SET DEFAULT nextval('public.training_accounts_id_seq'::regclass);


--
-- Name: training_opportunities id; Type: DEFAULT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.training_opportunities ALTER COLUMN id SET DEFAULT nextval('public.training_opportunities_id_seq'::regclass);


--
-- Name: training_opportunity_batches id; Type: DEFAULT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.training_opportunity_batches ALTER COLUMN id SET DEFAULT nextval('public.training_opportunity_batches_id_seq'::regclass);


--
-- Name: training_orders id; Type: DEFAULT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.training_orders ALTER COLUMN id SET DEFAULT nextval('public.training_orders_id_seq'::regclass);


--
-- Name: training_positions id; Type: DEFAULT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.training_positions ALTER COLUMN id SET DEFAULT nextval('public.training_positions_id_seq'::regclass);


--
-- Name: training_replay_bars id; Type: DEFAULT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.training_replay_bars ALTER COLUMN id SET DEFAULT nextval('public.training_replay_bars_id_seq'::regclass);


--
-- Name: training_results id; Type: DEFAULT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.training_results ALTER COLUMN id SET DEFAULT nextval('public.training_results_id_seq'::regclass);


--
-- Name: training_sessions id; Type: DEFAULT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.training_sessions ALTER COLUMN id SET DEFAULT nextval('public.training_sessions_id_seq'::regclass);


--
-- Name: training_snapshots id; Type: DEFAULT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.training_snapshots ALTER COLUMN id SET DEFAULT nextval('public.training_snapshots_id_seq'::regclass);


--
-- Name: training_trades id; Type: DEFAULT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.training_trades ALTER COLUMN id SET DEFAULT nextval('public.training_trades_id_seq'::regclass);


--
-- Name: training_accounts training_accounts_pkey; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.training_accounts
    ADD CONSTRAINT training_accounts_pkey PRIMARY KEY (id);


--
-- Name: training_accounts training_accounts_user_id_key; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.training_accounts
    ADD CONSTRAINT training_accounts_user_id_key UNIQUE (user_id);


--
-- Name: training_opportunities training_opportunities_opportunity_id_key; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.training_opportunities
    ADD CONSTRAINT training_opportunities_opportunity_id_key UNIQUE (opportunity_id);


--
-- Name: training_opportunities training_opportunities_pkey; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.training_opportunities
    ADD CONSTRAINT training_opportunities_pkey PRIMARY KEY (id);


--
-- Name: training_opportunity_batches training_opportunity_batches_batch_id_key; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.training_opportunity_batches
    ADD CONSTRAINT training_opportunity_batches_batch_id_key UNIQUE (batch_id);


--
-- Name: training_opportunity_batches training_opportunity_batches_pkey; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.training_opportunity_batches
    ADD CONSTRAINT training_opportunity_batches_pkey PRIMARY KEY (id);


--
-- Name: training_orders training_orders_order_id_key; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.training_orders
    ADD CONSTRAINT training_orders_order_id_key UNIQUE (order_id);


--
-- Name: training_orders training_orders_pkey; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.training_orders
    ADD CONSTRAINT training_orders_pkey PRIMARY KEY (id);


--
-- Name: training_positions training_positions_pkey; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.training_positions
    ADD CONSTRAINT training_positions_pkey PRIMARY KEY (id);


--
-- Name: training_positions training_positions_session_id_key; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.training_positions
    ADD CONSTRAINT training_positions_session_id_key UNIQUE (session_id);


--
-- Name: training_ranking_snapshots training_ranking_snapshots_pkey; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.training_ranking_snapshots
    ADD CONSTRAINT training_ranking_snapshots_pkey PRIMARY KEY (snapshot_date, ranking_type, ranking_period, user_id);


--
-- Name: training_replay_bars training_replay_bars_pkey; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.training_replay_bars
    ADD CONSTRAINT training_replay_bars_pkey PRIMARY KEY (id);


--
-- Name: training_replay_bars training_replay_bars_session_id_bar_index_key; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.training_replay_bars
    ADD CONSTRAINT training_replay_bars_session_id_bar_index_key UNIQUE (session_id, bar_index);


--
-- Name: training_results training_results_pkey; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.training_results
    ADD CONSTRAINT training_results_pkey PRIMARY KEY (id);


--
-- Name: training_results training_results_result_id_key; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.training_results
    ADD CONSTRAINT training_results_result_id_key UNIQUE (result_id);


--
-- Name: training_results training_results_session_id_key; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.training_results
    ADD CONSTRAINT training_results_session_id_key UNIQUE (session_id);


--
-- Name: training_sessions training_sessions_opportunity_id_key; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.training_sessions
    ADD CONSTRAINT training_sessions_opportunity_id_key UNIQUE (opportunity_id);


--
-- Name: training_sessions training_sessions_pkey; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.training_sessions
    ADD CONSTRAINT training_sessions_pkey PRIMARY KEY (id);


--
-- Name: training_sessions training_sessions_session_id_key; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.training_sessions
    ADD CONSTRAINT training_sessions_session_id_key UNIQUE (session_id);


--
-- Name: training_snapshots training_snapshots_pkey; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.training_snapshots
    ADD CONSTRAINT training_snapshots_pkey PRIMARY KEY (id);


--
-- Name: training_snapshots training_snapshots_snapshot_id_key; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.training_snapshots
    ADD CONSTRAINT training_snapshots_snapshot_id_key UNIQUE (snapshot_id);


--
-- Name: training_trades training_trades_pkey; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.training_trades
    ADD CONSTRAINT training_trades_pkey PRIMARY KEY (id);


--
-- Name: training_trades training_trades_trade_id_key; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.training_trades
    ADD CONSTRAINT training_trades_trade_id_key UNIQUE (trade_id);


--
-- Name: idx_training_opportunities_batch_seq; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE INDEX idx_training_opportunities_batch_seq ON public.training_opportunities USING btree (batch_id, sequence_no);


--
-- Name: idx_training_opportunity_batches_user_status; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE INDEX idx_training_opportunity_batches_user_status ON public.training_opportunity_batches USING btree (user_id, status);


--
-- Name: idx_training_orders_session_status; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE INDEX idx_training_orders_session_status ON public.training_orders USING btree (session_id, status);


--
-- Name: idx_training_ranking_snapshots_type_period_date; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE INDEX idx_training_ranking_snapshots_type_period_date ON public.training_ranking_snapshots USING btree (ranking_type, ranking_period, snapshot_date DESC);


--
-- Name: idx_training_ranking_snapshots_type_period_rank; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE INDEX idx_training_ranking_snapshots_type_period_rank ON public.training_ranking_snapshots USING btree (ranking_type, ranking_period, rank);


--
-- Name: idx_training_results_completed_user; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE INDEX idx_training_results_completed_user ON public.training_results USING btree (completed_at, user_id);


--
-- Name: idx_training_results_return_rate; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE INDEX idx_training_results_return_rate ON public.training_results USING btree (return_rate);


--
-- Name: idx_training_results_user_session; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE INDEX idx_training_results_user_session ON public.training_results USING btree (user_id, session_id);


--
-- Name: idx_training_sessions_blind_user_session; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE INDEX idx_training_sessions_blind_user_session ON public.training_sessions USING btree (blind_mode, user_id, session_id);


--
-- Name: idx_training_sessions_user_status; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE INDEX idx_training_sessions_user_status ON public.training_sessions USING btree (user_id, status);


--
-- Name: idx_training_snapshots_session_cursor; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE INDEX idx_training_snapshots_session_cursor ON public.training_snapshots USING btree (session_id, bar_index, stage);


--
-- Name: idx_training_trades_session; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE INDEX idx_training_trades_session ON public.training_trades USING btree (session_id, bar_index, stage);


--
-- Name: uk_training_results_user_symbol_date; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE UNIQUE INDEX uk_training_results_user_symbol_date ON public.training_results USING btree (user_id, symbol, start_trade_date);


--
-- Name: uk_training_results_user_symbol_date_guard; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE UNIQUE INDEX uk_training_results_user_symbol_date_guard ON public.training_opportunities USING btree (user_id, symbol, start_trade_date);


--
-- PostgreSQL database dump complete
--

