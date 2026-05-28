#!/bin/sh
# Wipes local Postgres data and recreates schema from init.sql (dev only).
docker compose down -v
docker compose up -d postgres
sleep 5
docker compose up -d --build
