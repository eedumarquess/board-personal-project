FROM node:22-alpine AS build
WORKDIR /src
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
ARG VITE_NOME=""
ARG VITE_GATOS=""
ENV VITE_NOME=$VITE_NOME VITE_GATOS=$VITE_GATOS
RUN npm run build

FROM caddy:2-alpine
COPY --from=build /src/dist /srv
