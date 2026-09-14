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
-- Name: notification; Type: TABLE; Schema: public; Owner: quantlab
--

CREATE TABLE public.notification (
    id bigint NOT NULL,
    user_id bigint NOT NULL,
    type integer NOT NULL,
    title character varying(256) NOT NULL,
    content text DEFAULT ''::text NOT NULL,
    status integer DEFAULT 1 NOT NULL,
    read_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


ALTER TABLE public.notification OWNER TO quantlab;

--
-- Name: notification_id_seq; Type: SEQUENCE; Schema: public; Owner: quantlab
--

CREATE SEQUENCE public.notification_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.notification_id_seq OWNER TO quantlab;

--
-- Name: notification_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: quantlab
--

ALTER SEQUENCE public.notification_id_seq OWNED BY public.notification.id;


--
-- Name: notification_preference; Type: TABLE; Schema: public; Owner: quantlab
--

CREATE TABLE public.notification_preference (
    user_id bigint NOT NULL,
    in_app_enabled boolean DEFAULT true NOT NULL,
    email_enabled boolean DEFAULT false NOT NULL,
    webhook_enabled boolean DEFAULT false NOT NULL,
    push_enabled boolean DEFAULT false NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);


ALTER TABLE public.notification_preference OWNER TO quantlab;

--
-- Name: notification_subscription; Type: TABLE; Schema: public; Owner: quantlab
--

CREATE TABLE public.notification_subscription (
    id bigint NOT NULL,
    subscriber_id bigint NOT NULL,
    object_type character varying(64) NOT NULL,
    object_id bigint NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


ALTER TABLE public.notification_subscription OWNER TO quantlab;

--
-- Name: notification_subscription_id_seq; Type: SEQUENCE; Schema: public; Owner: quantlab
--

CREATE SEQUENCE public.notification_subscription_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.notification_subscription_id_seq OWNER TO quantlab;

--
-- Name: notification_subscription_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: quantlab
--

ALTER SEQUENCE public.notification_subscription_id_seq OWNED BY public.notification_subscription.id;


--
-- Name: notification id; Type: DEFAULT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.notification ALTER COLUMN id SET DEFAULT nextval('public.notification_id_seq'::regclass);


--
-- Name: notification_subscription id; Type: DEFAULT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.notification_subscription ALTER COLUMN id SET DEFAULT nextval('public.notification_subscription_id_seq'::regclass);


--
-- Name: notification notification_pkey; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.notification
    ADD CONSTRAINT notification_pkey PRIMARY KEY (id);


--
-- Name: notification_preference notification_preference_pkey; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.notification_preference
    ADD CONSTRAINT notification_preference_pkey PRIMARY KEY (user_id);


--
-- Name: notification_subscription notification_subscription_pkey; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.notification_subscription
    ADD CONSTRAINT notification_subscription_pkey PRIMARY KEY (id);


--
-- Name: idx_notification_subscription_subscriber; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE INDEX idx_notification_subscription_subscriber ON public.notification_subscription USING btree (subscriber_id, created_at DESC);


--
-- Name: idx_notification_user_created; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE INDEX idx_notification_user_created ON public.notification USING btree (user_id, created_at DESC);


--
-- Name: idx_notification_user_status; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE INDEX idx_notification_user_status ON public.notification USING btree (user_id, status);


--
-- Name: uniq_notification_subscription_triple; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE UNIQUE INDEX uniq_notification_subscription_triple ON public.notification_subscription USING btree (subscriber_id, object_type, object_id);


--
-- PostgreSQL database dump complete
--

