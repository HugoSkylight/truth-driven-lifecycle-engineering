class OrderService:
    def __init__(self) -> None:
        self.orders: list[dict] = []

    def create(self, amount: int) -> dict:
        if amount <= 0:
            raise ValueError("amount must be positive")
        order = {"id": len(self.orders) + 1, "amount": amount}
        self.orders.append(order)
        return order
