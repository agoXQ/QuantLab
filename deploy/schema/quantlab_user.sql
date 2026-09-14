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
-- Name: app_user; Type: TABLE; Schema: public; Owner: quantlab
--

CREATE TABLE public.app_user (
    id bigint NOT NULL,
    username character varying(64) NOT NULL,
    email character varying(256) NOT NULL,
    password_hash character varying(256) NOT NULL,
    avatar text,
    bio text,
    nickname character varying(128),
    location character varying(128),
    status integer DEFAULT 1 NOT NULL,
    creator_status integer DEFAULT 0 NOT NULL,
    verified_status integer DEFAULT 0 NOT NULL,
    membership_tier character varying(32) DEFAULT 'FREE'::character varying NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    last_login_at timestamp with time zone,
    strategy_count bigint DEFAULT 0 NOT NULL,
    backtest_count bigint DEFAULT 0 NOT NULL
);


ALTER TABLE public.app_user OWNER TO quantlab;

--
-- Name: app_user_id_seq; Type: SEQUENCE; Schema: public; Owner: quantlab
--

CREATE SEQUENCE public.app_user_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.app_user_id_seq OWNER TO quantlab;

--
-- Name: app_user_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: quantlab
--

ALTER SEQUENCE public.app_user_id_seq OWNED BY public.app_user.id;


--
-- Name: user_follow; Type: TABLE; Schema: public; Owner: quantlab
--

CREATE TABLE public.user_follow (
    id bigint NOT NULL,
    follower_id bigint NOT NULL,
    followee_id bigint NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


ALTER TABLE public.user_follow OWNER TO quantlab;

--
-- Name: user_follow_id_seq; Type: SEQUENCE; Schema: public; Owner: quantlab
--

CREATE SEQUENCE public.user_follow_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.user_follow_id_seq OWNER TO quantlab;

--
-- Name: user_follow_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: quantlab
--

ALTER SEQUENCE public.user_follow_id_seq OWNED BY public.user_follow.id;


--
-- Name: app_user id; Type: DEFAULT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.app_user ALTER COLUMN id SET DEFAULT nextval('public.app_user_id_seq'::regclass);


--
-- Name: user_follow id; Type: DEFAULT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.user_follow ALTER COLUMN id SET DEFAULT nextval('public.user_follow_id_seq'::regclass);


--
-- Name: app_user app_user_pkey; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.app_user
    ADD CONSTRAINT app_user_pkey PRIMARY KEY (id);


--
-- Name: user_follow user_follow_pkey; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.user_follow
    ADD CONSTRAINT user_follow_pkey PRIMARY KEY (id);


--
-- Name: idx_user_follow_followee; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE INDEX idx_user_follow_followee ON public.user_follow USING btree (followee_id, created_at DESC);


--
-- Name: idx_user_follow_follower; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE INDEX idx_user_follow_follower ON public.user_follow USING btree (follower_id, created_at DESC);


--
-- Name: uniq_app_user_email; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE UNIQUE INDEX uniq_app_user_email ON public.app_user USING btree (lower((email)::text));


--
-- Name: uniq_app_user_username; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE UNIQUE INDEX uniq_app_user_username ON public.app_user USING btree (lower((username)::text));


--
-- Name: uniq_user_follow_pair; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE UNIQUE INDEX uniq_user_follow_pair ON public.user_follow USING btree (follower_id, followee_id);


--
-- PostgreSQL database dump complete
--

