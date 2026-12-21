# JustBookIt — Project Context

## What it is
JustBookIt is a movie-ticket booking app you use by chatting. The user talks to an AI assistant to find movies, see showtimes at nearby theatres, pick seats on a seat map and pay through Stripe Checkout. Typed messages and button taps both go through the same AI chat request.

## Repositories
1. **JustBookIt-FE**: Expo SDK 54 app (React Native 0.81 + react-native-web, Expo Router, TypeScript). Runs on iOS, Android and web. The web build is deployed on Vercel (just-book-it-ok.vercel.app).
2. **JustBookIt-AI-layer**: Python FastAPI service. Uses OpenRouter for the LLM and embeddings. Deployed at movie-booking-ai-agent.vercel.app.
3. **JustBookIt-BE**: Go backend (Gin, Go module `ticketBookingSystem`), MongoDB (database `ticket-booking-system`, with Atlas Vector Search), and Stripe.

## Architecture
App → AI layer → backend REST API → MongoDB / Stripe.
- The app only talks to the AI layer, never to the backend directly.
- Each AI request: (1) the LLM pulls out the intent and details, (2) an orchestrator calls the backend and keeps conversation state for each device, (3) the LLM writes a 1–2 sentence reply.
- The AI layer returns the intent, a short chat reply and the raw backend data. The app shows the reply as text and turns the data into cards.
- Stripe notifies the backend through a webhook when a checkout finishes.

## User flow
1. **Search movies**: by name, or by description (e.g. "a movie about dreaming"). Returns movie cards.
2. **Showtimes**: tap a movie to see its details plus theatres within 10 km, each with show times grouped by format (2D / 3D / IMAX / 4DX).
3. **Seats**: tap a show to open the seat map (VIP / Regular seats, aisles, exits, screen). Select seats by tapping, or type them, e.g. "A1, A2".
4. **Book**: "Proceed to booking" reserves the seats, creates a pending booking and returns a Stripe Checkout link. The user can also give a number of seats, and the backend picks the best ones.
5. **Pay**: a booking summary card shows ticket price, convenience fee and total, with a Pay button that opens Stripe Checkout.
6. **Return**: Stripe sends the user back to a payment success or cancel screen in the app. After a successful payment the app fetches the booking and shows a confirmation card. The webhook marks the booking confirmed.

## Backend (JustBookIt-BE)
Layered structure: `controller` → `service` → `repository`, wired up in `server/router.go`.

What it handles:
- **Movies**: paged listing and search. Search combines a text match on title/description with vector similarity over movie embeddings stored in `knowledge_chunks`.
- **Showtimes**: finds theatres near the user's location and the movie's upcoming shows at each.
- **Seat layouts**: returns a show's full seat map.
- **Bookings**: reserves seats, creates bookings, starts Stripe Checkout, and lists or fetches a user's bookings.
- **Payments**: a Stripe webhook confirms bookings after checkout.
- **Conversation state**: stores and clears the chat state for each device, used by the AI layer.
- **Knowledge chunks**: stores movie descriptions and their embeddings for vector search.

Middleware handles auth for booking, ticket and state routes, and sets the user's location for the nearby search.

### Booking logic
- **Automatic seat choice** (`tools/seatSelection.go`, `FindBestSeats`): finds every run of N free seats side by side (aisles excluded). It scores each run by how far it is from the centre row and column, adds a penalty if the run would leave one empty seat stranded, and picks the lowest score.
- **Reservation**: one conditional MongoDB bulk write per request (seat `available` → `reserved`, with the booking id). It succeeds only if every requested seat was free.
- **Booking**: 12-character random booking id, movie name, poster, show time, seats, pending status, payment method Stripe. Price is ₹100 per seat plus a 5% convenience fee, charged in INR through Stripe Checkout.
- **Statuses**: booking `pending / confirmed / cancelled`; payment `pending / completed / failed`; seat `available / reserved`.

### MongoDB collections
- `movie`: title, duration, release_date, genres, cast, description, poster_url
- `show`: movie_id, movie_title, screen_number, show_timing_epoch, show_type, location_id, exits, seat_rows [{row, seats [{type, status, booking_id, seat_number, cost}]}], aisles {vertical_after_seat_indexes, horizontal_after_rows}, price_label
- `location`: name, address, GeoJSON Point (for nearby searches)
- `booking`: booking_id, user_id, show_id, movie_name, movie_poster, show_timing_epoch, seat_numbers, payment_info, status
- `user_state`: device_id, movie, no_of_seats, seat_numbers, movie_id, intent, show_id, booking_id, updated_at
- `knowledge_chunks`: source, source_id, content, embedding, metadata, created_at, updated_at (Atlas vector index)

## AI layer (JustBookIt-AI-layer)
Files: `main.py` (app, CORS), `router.py` (routes), `agent.py` (LLM calls, embeddings job), `orchastrator.py` (intent handling and state), `api_client/` (backend and embedding clients), `tools/seats.py` (counts free seats).

What it does:
- **Chat queries**: takes the user's message (plus any IDs or seats sent by the app's buttons) and a device id, and returns the intent, reply and data.
- **Embeddings job**: writes a text description of every movie, embeds it and saves it to the backend for vector search.

### Intents
`search_all_movies`, `movie_show_timetable`, `query_seats`, `book_movie`, `get_booking`, `small_talk`, `unsupported_feature`, `unknown`. The orchestrator can also return `need_more_info` when a required detail is missing. Besides the intent, the LLM extracts the movie, time, number of seats and seat numbers. A bare reply like "Dune", "3" or "A2, J2" comes back as `unknown` with that detail filled in.

### Orchestrator behaviour
- Loads the device's state from the backend, then fills in new details. Values sent by the app take priority over values from the LLM. If the new intent is `unknown` or small talk, the previous intent is kept.
- `search_all_movies`: embeds the search text and runs the combined text + vector search. If that fails, it falls back to plain text search.
- `movie_show_timetable`: works out the movie (from the app, or the first text-search match), then returns the movie details and its shows.
- `query_seats`: needs a show. Returns the seat layout and the number of free seats, then sets the next intent to `book_movie`.
- `book_movie`: steps through whatever is missing (movie → shows → seat map). Once it has seats or a seat count, it books. On success it clears the state and stores the booking id. On failure it keeps the movie and show so the user can pick other seats.
- `get_booking`: fetches a booking by the booking id sent by the app.
- The embedding client retries when the provider rate-limits, errors or times out.

### Reply generation
A second LLM call writes a short plain-text reply (1–2 sentences) that says what happened and what to do next. It deliberately doesn't repeat data, IDs or technical details, because the cards already show them.

### Scripts
`scripts/generate_shows_from_movie_id.js` is a mongo shell script that creates sample shows for one movie on one date across chosen theatres. Seat maps, aisles, formats and screens are random.

## Frontend (JustBookIt-FE)
- **Screens**: `app/(tabs)/index.tsx` is the single chat screen (tab bar hidden). `app/payment/success.tsx` and `app/payment/cancel.tsx` show a short status screen, then return to the chat. The deep-link scheme is `ticketbookingsystemfe`.
- **Chat**: user and assistant messages, typing indicator, input box, and suggestion chips that change with the last intent.
- **Cards** (`components/chat/cards.tsx`): movie list; movie details with each theatre's show-time tickets (coloured by format); the seat map (VIP / Regular, booked / reserved / selected states, aisles, exits, screen, running total, Proceed to booking); the booking summary (poster, movie, show time, price breakdown, Stripe option, Pay); the booking confirmation.
- **Typed seats**: entering "A1, A2" while a seat map is open selects those seats in the app, after checking they're free.
- **AI client** (`services/ai-chat.ts`): sends every chat request to the AI layer, whose address comes from an environment variable, `app.json` (production) or the development machine. Converts each intent's data into typed shapes for the cards.
- **Persistence** (`services/chat-storage.*`): device id (UUID), chat history, context and last intent are saved in expo-sqlite on phones and localStorage on web. On reopen the history comes back, but movie, show and seat selections are reset.
- **After payment**: on a success redirect the app waits 2.5 seconds, asks the AI layer for the booking, then shows the confirmation card.
