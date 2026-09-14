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
-- Name: formula_compile_log; Type: TABLE; Schema: public; Owner: quantlab
--

CREATE TABLE public.formula_compile_log (
    id bigint NOT NULL,
    formula_hash character varying(64) NOT NULL,
    formula text NOT NULL,
    success boolean DEFAULT false NOT NULL,
    error_code integer DEFAULT 0 NOT NULL,
    compile_time_ms integer DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


ALTER TABLE public.formula_compile_log OWNER TO quantlab;

--
-- Name: formula_compile_log_id_seq; Type: SEQUENCE; Schema: public; Owner: quantlab
--

CREATE SEQUENCE public.formula_compile_log_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.formula_compile_log_id_seq OWNER TO quantlab;

--
-- Name: formula_compile_log_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: quantlab
--

ALTER SEQUENCE public.formula_compile_log_id_seq OWNED BY public.formula_compile_log.id;


--
-- Name: saved_formula; Type: TABLE; Schema: public; Owner: quantlab
--

CREATE TABLE public.saved_formula (
    id bigint NOT NULL,
    owner_id bigint NOT NULL,
    name character varying(128) NOT NULL,
    rule_type character varying(32) NOT NULL,
    expression text NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL,
    visibility integer DEFAULT 1 NOT NULL
);


ALTER TABLE public.saved_formula OWNER TO quantlab;

--
-- Name: saved_formula_id_seq; Type: SEQUENCE; Schema: public; Owner: quantlab
--

CREATE SEQUENCE public.saved_formula_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.saved_formula_id_seq OWNER TO quantlab;

--
-- Name: saved_formula_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: quantlab
--

ALTER SEQUENCE public.saved_formula_id_seq OWNED BY public.saved_formula.id;


--
-- Name: formula_compile_log id; Type: DEFAULT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.formula_compile_log ALTER COLUMN id SET DEFAULT nextval('public.formula_compile_log_id_seq'::regclass);


--
-- Name: saved_formula id; Type: DEFAULT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.saved_formula ALTER COLUMN id SET DEFAULT nextval('public.saved_formula_id_seq'::regclass);


--
-- Name: formula_compile_log formula_compile_log_pkey; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.formula_compile_log
    ADD CONSTRAINT formula_compile_log_pkey PRIMARY KEY (id);


--
-- Name: saved_formula saved_formula_pkey; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.saved_formula
    ADD CONSTRAINT saved_formula_pkey PRIMARY KEY (id);


--
-- Name: idx_formula_compile_log_hash; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE INDEX idx_formula_compile_log_hash ON public.formula_compile_log USING btree (formula_hash);


--
-- Name: idx_saved_formula_owner_type; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE INDEX idx_saved_formula_owner_type ON public.saved_formula USING btree (owner_id, rule_type, updated_at DESC);


--
-- Name: idx_saved_formula_owner_updated; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE INDEX idx_saved_formula_owner_updated ON public.saved_formula USING btree (owner_id, updated_at DESC);


--
-- Name: idx_saved_formula_public_updated; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE INDEX idx_saved_formula_public_updated ON public.saved_formula USING btree (visibility, updated_at DESC, id DESC);


--
-- PostgreSQL database dump complete
--

