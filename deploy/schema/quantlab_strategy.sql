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
-- Name: strategy; Type: TABLE; Schema: public; Owner: quantlab
--

CREATE TABLE public.strategy (
    id bigint NOT NULL,
    author_id bigint,
    title character varying(256) NOT NULL,
    description text,
    category character varying(64),
    tags text[] DEFAULT '{}'::text[] NOT NULL,
    current_version_id bigint,
    status character varying(32) DEFAULT 'DRAFT'::character varying NOT NULL,
    visibility character varying(32) DEFAULT 'PRIVATE'::character varying NOT NULL,
    source_strategy_id bigint,
    view_count bigint DEFAULT 0 NOT NULL,
    favorite_count bigint DEFAULT 0 NOT NULL,
    fork_count bigint DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    published_at timestamp with time zone,
    archived_at timestamp with time zone
);


ALTER TABLE public.strategy OWNER TO quantlab;

--
-- Name: strategy_fork; Type: TABLE; Schema: public; Owner: quantlab
--

CREATE TABLE public.strategy_fork (
    id bigint NOT NULL,
    source_strategy_id bigint NOT NULL,
    target_strategy_id bigint NOT NULL,
    creator_id bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


ALTER TABLE public.strategy_fork OWNER TO quantlab;

--
-- Name: strategy_fork_id_seq; Type: SEQUENCE; Schema: public; Owner: quantlab
--

CREATE SEQUENCE public.strategy_fork_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.strategy_fork_id_seq OWNER TO quantlab;

--
-- Name: strategy_fork_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: quantlab
--

ALTER SEQUENCE public.strategy_fork_id_seq OWNED BY public.strategy_fork.id;


--
-- Name: strategy_id_seq; Type: SEQUENCE; Schema: public; Owner: quantlab
--

CREATE SEQUENCE public.strategy_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.strategy_id_seq OWNER TO quantlab;

--
-- Name: strategy_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: quantlab
--

ALTER SEQUENCE public.strategy_id_seq OWNED BY public.strategy.id;


--
-- Name: strategy_version; Type: TABLE; Schema: public; Owner: quantlab
--

CREATE TABLE public.strategy_version (
    id bigint NOT NULL,
    strategy_id bigint NOT NULL,
    version_no character varying(32) NOT NULL,
    formula_text text NOT NULL,
    buy_rule text,
    sell_rule text,
    risk_rule text,
    position_rule text,
    rebalance_rule text,
    change_log text,
    created_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    ranking_rule text
);


ALTER TABLE public.strategy_version OWNER TO quantlab;

--
-- Name: strategy_version_id_seq; Type: SEQUENCE; Schema: public; Owner: quantlab
--

CREATE SEQUENCE public.strategy_version_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.strategy_version_id_seq OWNER TO quantlab;

--
-- Name: strategy_version_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: quantlab
--

ALTER SEQUENCE public.strategy_version_id_seq OWNED BY public.strategy_version.id;


--
-- Name: strategy id; Type: DEFAULT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.strategy ALTER COLUMN id SET DEFAULT nextval('public.strategy_id_seq'::regclass);


--
-- Name: strategy_fork id; Type: DEFAULT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.strategy_fork ALTER COLUMN id SET DEFAULT nextval('public.strategy_fork_id_seq'::regclass);


--
-- Name: strategy_version id; Type: DEFAULT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.strategy_version ALTER COLUMN id SET DEFAULT nextval('public.strategy_version_id_seq'::regclass);


--
-- Name: strategy_fork strategy_fork_pkey; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.strategy_fork
    ADD CONSTRAINT strategy_fork_pkey PRIMARY KEY (id);


--
-- Name: strategy strategy_pkey; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.strategy
    ADD CONSTRAINT strategy_pkey PRIMARY KEY (id);


--
-- Name: strategy_version strategy_version_pkey; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.strategy_version
    ADD CONSTRAINT strategy_version_pkey PRIMARY KEY (id);


--
-- Name: idx_strategy_author; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE INDEX idx_strategy_author ON public.strategy USING btree (author_id, created_at DESC);


--
-- Name: idx_strategy_fork_source; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE INDEX idx_strategy_fork_source ON public.strategy_fork USING btree (source_strategy_id, created_at DESC);


--
-- Name: idx_strategy_status; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE INDEX idx_strategy_status ON public.strategy USING btree (status);


--
-- Name: idx_strategy_version_strategy; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE INDEX idx_strategy_version_strategy ON public.strategy_version USING btree (strategy_id, id DESC);


--
-- Name: idx_strategy_visibility; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE INDEX idx_strategy_visibility ON public.strategy USING btree (visibility, created_at DESC);


--
-- Name: strategy_version strategy_version_strategy_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.strategy_version
    ADD CONSTRAINT strategy_version_strategy_id_fkey FOREIGN KEY (strategy_id) REFERENCES public.strategy(id) ON DELETE CASCADE;


--
-- PostgreSQL database dump complete
--

