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
-- Name: community_comment; Type: TABLE; Schema: public; Owner: quantlab
--

CREATE TABLE public.community_comment (
    id bigint NOT NULL,
    content_id bigint NOT NULL,
    user_id bigint NOT NULL,
    parent_id bigint DEFAULT 0 NOT NULL,
    body text NOT NULL,
    status character varying(32) DEFAULT 'active'::character varying NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


ALTER TABLE public.community_comment OWNER TO quantlab;

--
-- Name: community_comment_id_seq; Type: SEQUENCE; Schema: public; Owner: quantlab
--

CREATE SEQUENCE public.community_comment_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.community_comment_id_seq OWNER TO quantlab;

--
-- Name: community_comment_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: quantlab
--

ALTER SEQUENCE public.community_comment_id_seq OWNED BY public.community_comment.id;


--
-- Name: community_content; Type: TABLE; Schema: public; Owner: quantlab
--

CREATE TABLE public.community_content (
    extra jsonb DEFAULT '{}'::jsonb NOT NULL,
    id bigint NOT NULL,
    content_type character varying(64) NOT NULL,
    object_id bigint DEFAULT 0 NOT NULL,
    author_id bigint NOT NULL,
    title character varying(256) NOT NULL,
    summary text DEFAULT ''::text NOT NULL,
    visibility integer DEFAULT 2 NOT NULL,
    status integer DEFAULT 2 NOT NULL,
    like_count bigint DEFAULT 0 NOT NULL,
    favorite_count bigint DEFAULT 0 NOT NULL,
    comment_count bigint DEFAULT 0 NOT NULL,
    view_count bigint DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


ALTER TABLE public.community_content OWNER TO quantlab;

--
-- Name: community_content_favorite; Type: TABLE; Schema: public; Owner: quantlab
--

CREATE TABLE public.community_content_favorite (
    content_id bigint NOT NULL,
    user_id bigint NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


ALTER TABLE public.community_content_favorite OWNER TO quantlab;

--
-- Name: community_content_id_seq; Type: SEQUENCE; Schema: public; Owner: quantlab
--

CREATE SEQUENCE public.community_content_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.community_content_id_seq OWNER TO quantlab;

--
-- Name: community_content_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: quantlab
--

ALTER SEQUENCE public.community_content_id_seq OWNED BY public.community_content.id;


--
-- Name: community_content_like; Type: TABLE; Schema: public; Owner: quantlab
--

CREATE TABLE public.community_content_like (
    content_id bigint NOT NULL,
    user_id bigint NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


ALTER TABLE public.community_content_like OWNER TO quantlab;

--
-- Name: community_comment id; Type: DEFAULT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.community_comment ALTER COLUMN id SET DEFAULT nextval('public.community_comment_id_seq'::regclass);


--
-- Name: community_content id; Type: DEFAULT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.community_content ALTER COLUMN id SET DEFAULT nextval('public.community_content_id_seq'::regclass);


--
-- Name: community_comment community_comment_pkey; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.community_comment
    ADD CONSTRAINT community_comment_pkey PRIMARY KEY (id);


--
-- Name: community_content_favorite community_content_favorite_pkey; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.community_content_favorite
    ADD CONSTRAINT community_content_favorite_pkey PRIMARY KEY (content_id, user_id);


--
-- Name: community_content_like community_content_like_pkey; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.community_content_like
    ADD CONSTRAINT community_content_like_pkey PRIMARY KEY (content_id, user_id);


--
-- Name: community_content community_content_pkey; Type: CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.community_content
    ADD CONSTRAINT community_content_pkey PRIMARY KEY (id);


--
-- Name: idx_community_comment_content; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE INDEX idx_community_comment_content ON public.community_comment USING btree (content_id, created_at, id);


--
-- Name: idx_community_comment_user; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE INDEX idx_community_comment_user ON public.community_comment USING btree (user_id, created_at DESC);


--
-- Name: idx_community_content_author; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE INDEX idx_community_content_author ON public.community_content USING btree (author_id, created_at DESC, id DESC);


--
-- Name: idx_community_content_feed; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE INDEX idx_community_content_feed ON public.community_content USING btree (status, visibility, created_at DESC, id DESC);


--
-- Name: idx_community_favorite_user; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE INDEX idx_community_favorite_user ON public.community_content_favorite USING btree (user_id, created_at DESC);


--
-- Name: idx_community_like_user; Type: INDEX; Schema: public; Owner: quantlab
--

CREATE INDEX idx_community_like_user ON public.community_content_like USING btree (user_id, created_at DESC);


--
-- Name: community_comment community_comment_content_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.community_comment
    ADD CONSTRAINT community_comment_content_id_fkey FOREIGN KEY (content_id) REFERENCES public.community_content(id);


--
-- Name: community_content_favorite community_content_favorite_content_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.community_content_favorite
    ADD CONSTRAINT community_content_favorite_content_id_fkey FOREIGN KEY (content_id) REFERENCES public.community_content(id);


--
-- Name: community_content_like community_content_like_content_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: quantlab
--

ALTER TABLE ONLY public.community_content_like
    ADD CONSTRAINT community_content_like_content_id_fkey FOREIGN KEY (content_id) REFERENCES public.community_content(id);


--
-- PostgreSQL database dump complete
--

