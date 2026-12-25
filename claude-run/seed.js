// Dummy test data for JustBookIt QA. Run inside the jbi-mongo container:
//   docker exec -i jbi-mongo mongosh --quiet ticket-booking-system < seed.js
// Wipes and re-creates the test database. NEVER point this at a real MongoDB.
// 16 matches EMBED_DIMS in llm_stub.py; JBI_EMBED_DIMS=2048 for the real nvidia/nemotron-3.5-embed-1b model (JBI_REAL_LLM=1).
const dims = parseInt((typeof process !== "undefined" && process.env.JBI_EMBED_DIMS) || "16", 10);
db.dropDatabase();
const now = Math.floor(Date.now() / 1000);
const day = 86400;
const movies = [
  { title: "Dune: Part Two", duration: 166, genres: ["Sci-Fi","Adventure"], cast: ["Timothee Chalamet","Zendaya"], description: "Paul Atreides unites with the Fremen on the desert planet Arrakis." },
  { title: "Inception", duration: 148, genres: ["Sci-Fi","Thriller"], cast: ["Leonardo DiCaprio"], description: "A thief who steals secrets through dream-sharing technology." },
  { title: "Interstellar", duration: 169, genres: ["Sci-Fi","Drama"], cast: ["Matthew McConaughey"], description: "Explorers travel through a wormhole in space to save humanity." },
].map(m => Object.assign(m, { release_date: new Date("2024-01-01"), poster_url: "https://example.com/poster.jpg" }));
const movieIds = db.movie.insertMany(movies).insertedIds;
// Optional paging fixture: JBI_BULK_MOVIES=N adds N filler movies (no shows) after the 3 real ones,
// e.g. JBI_BULK_MOVIES=105 to check the embeddings job pages past 100 movies. Off by default.
const bulk = parseInt((typeof process !== "undefined" && process.env.JBI_BULK_MOVIES) || "0", 10);
if (bulk > 0) db.movie.insertMany(Array.from({ length: bulk }, (_, i) => ({ title: "QA Filler " + String(i + 1).padStart(3, "0"), duration: 100, genres: ["Filler"], cast: [], description: "Filler movie for paging tests.", release_date: new Date("2020-01-01"), poster_url: "https://example.com/poster.jpg" })));
// Backend middleware hard-codes the user at lat 19.2151, lng 72.8405 (Mumbai).
const locs = db.location.insertMany([
  { name: "Test Cinema Near", address: "1 Test Road, Mumbai", location: { type: "Point", coordinates: [72.8410, 19.2160] } },
  { name: "Test Cinema Mid", address: "2 Test Road, Mumbai", location: { type: "Point", coordinates: [72.8600, 19.2300] } },
  { name: "Test Cinema Far (outside 10 km)", address: "Pune", location: { type: "Point", coordinates: [73.8567, 18.5204] } },
]).insertedIds;
db.location.createIndex({ location: "2dsphere" });
function seatRows() {
  const rows = [];
  "ABCDEFGH".split("").forEach((r, ri) => {
    const seats = [];
    for (let i = 1; i <= 12; i++) seats.push({ type: ri < 2 ? "VIP" : "Regular", status: "available", seat_number: r + i, cost: ri < 2 ? 250 : 150 });
    rows.push({ row: r, seats });
  });
  return rows;
}
const types = ["2D", "3D", "IMAX", "4DX"];
const shows = [];
Object.values(movieIds).forEach((mid, mi) => {
  Object.values(locs).forEach((lid, li) => {
    [1, 2].forEach(d => [18, 21].forEach((h, hi) => shows.push({
      movie_id: mid.toString(), movie_title: movies[mi].title, screen_number: li + 1,
      show_timing_epoch: now + d * day + h * 3600, show_type: types[(mi + li + hi) % 4],
      location_id: lid.toString(), exits: ["left", "right"], seat_rows: seatRows(),
      aisles: { vertical_after_seat_indexes: [3, 8], horizontal_after_rows: ["B"] }, price_label: 150,
    })));
  });
});
// One show with an AISLE seat inside row C (after C3) to check seat numbering skips aisles.
shows[2].seat_rows[2].seats.splice(3, 0, { type: "AISLE", status: "available", seat_number: "", cost: 0 });
// One show already in the past (should never be listed as upcoming).
shows.push(Object.assign({}, shows[0], { show_timing_epoch: now - day }));
// Optional fixture for the "missing shows" script (AI layer scripts/add_missing_shows.py): JBI_MISSING_SHOWS=1
// adds "QA No Shows" (no shows at all) and "QA Past Only" (one past show only). Off by default.
if ((typeof process !== "undefined" && process.env.JBI_MISSING_SHOWS) === "1") {
  const ms = db.movie.insertMany([
    { title: "QA No Shows", duration: 100, genres: ["QA"], cast: [], description: "Movie with no shows.", release_date: new Date("2020-01-01"), poster_url: "https://example.com/poster.jpg" },
    { title: "QA Past Only", duration: 100, genres: ["QA"], cast: [], description: "Movie with only a past show.", release_date: new Date("2020-01-01"), poster_url: "https://example.com/poster.jpg" },
  ]).insertedIds;
  shows.push(Object.assign({}, shows[0], { _id: undefined, movie_id: ms[1].toString(), movie_title: "QA Past Only", show_timing_epoch: now - 2 * day, seat_rows: seatRows() }));
  delete shows[shows.length - 1]._id;
}
db.show.insertMany(shows);
// One nearly-full show for edge cases: only A1, A2 free.
const nf = shows[1];
db.show.updateOne({ movie_id: nf.movie_id, show_timing_epoch: nf.show_timing_epoch, location_id: nf.location_id },
  [{ $set: { seat_rows: { $map: { input: "$seat_rows", as: "r", in: { row: "$$r.row", seats: { $map: { input: "$$r.seats", as: "s", in: { $mergeObjects: ["$$s", { status: { $cond: [{ $in: ["$$s.seat_number", ["A1","A2"]] }, "available", "reserved"] } }] } } } } } } } }]);
db.createCollection("knowledge_chunks");
// After a re-seed the old index is removed in the background; retry until its name is free.
for (let i = 0; i < 30; i++) { try { db.knowledge_chunks.createSearchIndex("vector_index", "vectorSearch", { fields: [{ type: "vector", path: "embedding", numDimensions: dims, similarity: "cosine" }] }); break; } catch (e) { if (i === 29) throw e; sleep(1000); } }
print(JSON.stringify({ movies: db.movie.countDocuments(), locations: db.location.countDocuments(), shows: db.show.countDocuments() }));
